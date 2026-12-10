package main

import (
	auth "MODULE_PATH/internal/auth"
	database "MODULE_PATH/internal/database"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

type apiConfig struct {
	fileserverHits atomic.Int32
	dbQueries      *database.Queries
	platform       string
	secret         string
	polka          string
}

type User struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Email     string    `json:"email"`
}

type Chirp struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Body      string    `json:"body"`
	UserID    uuid.UUID `json:"user_id"`
}

type Check struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type Webhooks struct {
	Event string            `json:"event"`
	Data  map[string]string `json:"data"`
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

func (apiCfg *apiConfig) Metrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(fmt.Appendf(nil, `<html>
  <body>
    <h1>Welcome, Chirpy Admin</h1>
    <p>Chirpy has been visited %d times!</p>
  </body>
</html>`, apiCfg.fileserverHits.Load()))
}

func (apiCfg *apiConfig) Reset(w http.ResponseWriter, r *http.Request) {
	if apiCfg.platform != "dev" {
		respondWithError(w, 403, "Reset is only allowed in dev environment")
		return
	}
	err := apiCfg.dbQueries.DeleteUsers(r.Context())
	if err != nil {
		respondWithError(w, 500, "Failed to delete users")
		return
	}
	apiCfg.fileserverHits.Store(0)
	respondWithJSON(w, 200, map[string]string{"message": "Users deleted successfully"})
}

func respondWithError(w http.ResponseWriter, code int, msg string) {
	respondWithJSON(w, code, map[string]string{"error": msg})
}

func respondWithJSON(w http.ResponseWriter, code int, payload interface{}) {
	dat, err := json.Marshal(payload)
	if err != nil {
		respondWithError(w, 500, "Failed to encode")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	w.Write(dat)
}

func (apiCfg *apiConfig) CreateUser(w http.ResponseWriter, r *http.Request) {
	decoder := json.NewDecoder(r.Body)
	var check Check
	err := decoder.Decode(&check)
	if err != nil {
		respondWithError(w, 400, "Failed to decode")
		return
	}
	newID := uuid.New()
	if len(check.Password) == 0 {
		respondWithError(w, 400, "No password given")
		return
	}
	hashedPassword, err := auth.HashPassword(check.Password)
	if err != nil {
		respondWithError(w, 500, "Failed to hash password")
		return
	}
	user, err := apiCfg.dbQueries.CreateUser(r.Context(), database.CreateUserParams{
		ID:             newID,
		Email:          check.Email,
		HashedPassword: hashedPassword,
	})
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		respondWithError(w, 400, "email already exists")
		return
	}
	if err != nil {
		respondWithError(w, 500, "Failed to create user")
		return
	}
	respondWithJSON(w, 201, struct {
		ID          uuid.UUID `json:"id"`
		CreatedAt   time.Time `json:"created_at"`
		UpdatedAt   time.Time `json:"updated_at"`
		Email       string    `json:"email"`
		IsChirpyRed bool      `json:"is_chirpy_red"`
	}{
		ID:          user.ID,
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   user.UpdatedAt,
		Email:       user.Email,
		IsChirpyRed: user.IsChirpyRed,
	})

}

func Cleanup(text string) string {
	splitCensored := strings.Split(text, " ")
	for i := range splitCensored {
		word := strings.ToLower(splitCensored[i])
		if word == "kerfuffle" || word == "sharbert" || word == "fornax" {
			splitCensored[i] = "****"
		}
	}
	censored := strings.Join(splitCensored, " ")
	return censored
}

func (apiCfg *apiConfig) CreateChirp(w http.ResponseWriter, r *http.Request) {
	getbearerToken, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, 401, "Unauthorized")
		return
	}
	userID, err := auth.ValidateJWT(getbearerToken, apiCfg.secret)
	if err != nil {
		respondWithError(w, 401, "Unauthorized")
		return
	}
	decoder := json.NewDecoder(r.Body)
	var chirp Chirp
	if err := decoder.Decode(&chirp); err != nil {
		respondWithError(w, 400, "Failed to decode")
		return
	}
	if utf8.RuneCountInString(chirp.Body) > 140 {
		respondWithError(w, 400, "Chirp is too long")
		return
	}

	newChirp := database.CreateChirpParams{
		Body:   Cleanup(chirp.Body),
		UserID: userID,
	}
	chirpCreated, err := apiCfg.dbQueries.CreateChirp(r.Context(), newChirp)
	if err != nil {
		respondWithError(w, 500, "Failed to create chirp")
		return
	}
	respondWithJSON(w, 201, Chirp(chirpCreated))
}

func (apiCfg *apiConfig) GetAllChirps(w http.ResponseWriter, r *http.Request) {
	var chirps []database.Chirp
	var err error

	s := r.URL.Query().Get("author_id")

	if s != "" {
		userID, err := uuid.Parse(s)
		if err != nil {
			respondWithError(w, 400, "Invalid user ID")
			return
		}

		_, err = apiCfg.dbQueries.GetUser(r.Context(), userID)

		if errors.Is(err, sql.ErrNoRows) {
			respondWithError(w, 404, "User not found")
			return
		} else if err != nil {
			respondWithError(w, 500, "Failed to get user")
			return
		}

		chirps, err = apiCfg.dbQueries.GetAllAuthorChirps(r.Context(), userID)
		if err != nil {
			respondWithError(w, 500, "Failed to get chirps")
			return
		}
	} else {
		chirps, err = apiCfg.dbQueries.GetAllChirps(r.Context())
		if err != nil {
			respondWithError(w, 500, "Failed to get chirps")
			return
		}
	}

	response := make([]Chirp, 0, len(chirps))
	for _, c := range chirps {
		response = append(response, Chirp(c))
	}

	d := r.URL.Query().Get("sort")

	if d == "desc" {
		sort.Slice(response, func(i, j int) bool { return response[i].CreatedAt.After(response[j].CreatedAt) })
	} else {
		sort.Slice(response, func(i, j int) bool { return response[i].CreatedAt.Before(response[j].CreatedAt) })
	}
	respondWithJSON(w, 200, response)
}

func (apiCfg *apiConfig) GetChirpByID(w http.ResponseWriter, r *http.Request) {
	chirpPath := r.PathValue("chirpID")
	path, err := uuid.Parse(chirpPath)
	if err != nil {
		respondWithError(w, 404, "Chirp doesn't exist")
		return
	}
	chirp, err := apiCfg.dbQueries.GetChirpByID(r.Context(), path)
	if errors.Is(err, sql.ErrNoRows) {
		respondWithError(w, 404, "Failed to get chirp by ID")
		return
	} else if err != nil {
		respondWithError(w, 500, "Failed to get chirp by ID")
		return
	}
	respondWithJSON(w, 200, Chirp(chirp))
}

func (apiCfg *apiConfig) Login(w http.ResponseWriter, r *http.Request) {
	decoder := json.NewDecoder(r.Body)
	var check Check
	if err := decoder.Decode(&check); err != nil {
		respondWithError(w, 400, "Failed to decode")
		return
	}

	user, err := apiCfg.dbQueries.GetUserByEmail(r.Context(), check.Email)
	if err != nil {
		respondWithError(w, 401, "Incorrect email or password")
		return
	}

	passwordMatches, err := auth.CheckPasswordHash(check.Password, user.HashedPassword)
	if err != nil || !passwordMatches {
		respondWithError(w, 401, "Incorrect email or password")
		return
	}

	accessToken, err := auth.MakeJWT(user.ID, apiCfg.secret, time.Hour)
	if err != nil {
		respondWithError(w, 500, "Failed to generate token")
		return
	}

	refreshToken := auth.MakeRefreshToken()
	refreshExpiresAt := time.Now().UTC().Add(60 * 24 * time.Hour)

	err = apiCfg.dbQueries.CreateRefreshToken(r.Context(),
		database.CreateRefreshTokenParams{
			Token:     refreshToken,
			UserID:    user.ID,
			ExpiresAt: refreshExpiresAt,
		},
	)

	if err != nil {
		respondWithError(w, 500, "Failed to save refresh token")
		return
	}

	respondWithJSON(w, 200, struct {
		ID           uuid.UUID `json:"id"`
		CreatedAt    time.Time `json:"created_at"`
		UpdatedAt    time.Time `json:"updated_at"`
		Email        string    `json:"email"`
		Token        string    `json:"token"`
		RefreshToken string    `json:"refresh_token"`
		IsChirpyRed  bool      `json:"is_chirpy_red"`
	}{
		ID:           user.ID,
		CreatedAt:    user.CreatedAt,
		UpdatedAt:    user.UpdatedAt,
		Email:        user.Email,
		Token:        accessToken,
		RefreshToken: refreshToken,
		IsChirpyRed:  user.IsChirpyRed,
	})

}

func (apiCfg *apiConfig) Refresh(w http.ResponseWriter, r *http.Request) {
	refreshToken, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Missing or malformed token")
		return
	}

	user, err := apiCfg.dbQueries.GetUserFromRefreshToken(r.Context(), refreshToken)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Invalid refresh token")
		return
	}

	accessToken, err := auth.MakeJWT(user.ID, apiCfg.secret, time.Hour)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't create access token")
		return
	}

	respondWithJSON(w, http.StatusOK, struct {
		Token string `json:"token"`
	}{Token: accessToken})
}

func (apiCfg *apiConfig) handlerRevoke(w http.ResponseWriter, r *http.Request) {
	refreshToken, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Missing or malformed token")
		return
	}

	if err := apiCfg.dbQueries.RevokeRefreshToken(r.Context(), refreshToken); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't revoke token")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (apiCfg *apiConfig) UserUpdate(w http.ResponseWriter, r *http.Request) {
	token, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Missing or malformed token")
		return
	}

	userID, err := auth.ValidateJWT(token, apiCfg.secret)
	if err != nil {
		respondWithError(w, 401, "Failed to validate token")
		return
	}

	var check Check
	decoder := json.NewDecoder(r.Body)
	err = decoder.Decode(&check)
	if err != nil {
		respondWithError(w, 400, "Failed to decode")
		return
	}

	hashedpassword, err := auth.HashPassword(check.Password)
	if err != nil {
		respondWithError(w, 500, "Failed to hash password")
		return
	}

	newInfo := database.UpdateEmailParams{
		Email:          check.Email,
		HashedPassword: hashedpassword,
		ID:             userID,
	}

	updatedUser, err := apiCfg.dbQueries.UpdateEmail(r.Context(), newInfo)
	if err != nil {
		respondWithError(w, 500, "Failed to update email and password")
		return
	}
	respondWithJSON(w, 200, struct {
		ID          uuid.UUID `json:"id"`
		CreatedAt   time.Time `json:"created_at"`
		UpdatedAt   time.Time `json:"updated_at"`
		Email       string    `json:"email"`
		IsChirpyRed bool      `json:"is_chirpy_red"`
	}{
		ID:          updatedUser.ID,
		CreatedAt:   updatedUser.CreatedAt,
		UpdatedAt:   updatedUser.UpdatedAt,
		Email:       updatedUser.Email,
		IsChirpyRed: updatedUser.IsChirpyRed,
	})

}

func (apiCfg *apiConfig) ValidateChirp(w http.ResponseWriter, r *http.Request) {
	decoder := json.NewDecoder(r.Body)
	var chirp Chirp
	if err := decoder.Decode(&chirp); err != nil {
		respondWithError(w, 400, "Failed to decode")
		return
	}

	if utf8.RuneCountInString(chirp.Body) > 140 {
		respondWithError(w, 400, "Chirp is too long")
		return
	}

	profaneWords := []string{"kerfuffle", "sharbert", "fornax"}
	cleanedBody := chirp.Body

	for _, word := range profaneWords {
		for {
			lowerBody := strings.ToLower(cleanedBody)
			index := strings.Index(lowerBody, word)

			if index == -1 {
				break
			}

			cleanedBody = cleanedBody[:index] + "****" + cleanedBody[index+len(word):]
		}
	}

	respondWithJSON(w, 200, struct {
		CleanedBody string `json:"cleaned_body"`
	}{
		CleanedBody: cleanedBody,
	})
}

func (apiCfg *apiConfig) DeleteChirp(w http.ResponseWriter, r *http.Request) {
	token, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Missing or malformed token")
		return
	}

	userID, err := auth.ValidateJWT(token, apiCfg.secret)
	if err != nil {
		respondWithError(w, 401, "Failed to validate token")
		return
	}

	chirpPath := r.PathValue("chirpID")
	path, err := uuid.Parse(chirpPath)
	if err != nil {
		respondWithError(w, 404, "Chirp doesn't exist")
		return
	}

	chirp, err := apiCfg.dbQueries.GetChirpByID(r.Context(), path)
	if errors.Is(err, sql.ErrNoRows) {
		respondWithError(w, 404, "Failed to get chirp by ID")
		return
	} else if err != nil {
		respondWithError(w, 500, "Failed to get chirp by ID")
		return
	}

	if userID != chirp.UserID {
		respondWithError(w, 403, "Chirp belongs to another user")
		return
	}

	err = apiCfg.dbQueries.DeleteChirp(r.Context(), chirp.ID)

	if err != nil {
		respondWithError(w, 500, "Failed to delete chirp")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (apiCfg *apiConfig) Webhooks(w http.ResponseWriter, r *http.Request) {
	key, err := auth.GetAPIKey(r.Header)
	if err != nil {
		respondWithError(w, 401, err.Error())
		return
	}
	if apiCfg.polka != key {
		respondWithError(w, http.StatusUnauthorized, "Authorization failed")
		return
	}
	decoder := json.NewDecoder(r.Body)
	var webhook Webhooks
	err = decoder.Decode(&webhook)
	if err != nil {
		respondWithError(w, 400, "Failed to decode")
		return
	}
	if webhook.Event != "user.upgraded" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	val, exist := webhook.Data["user_id"]
	if !exist {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	userID, err := uuid.Parse(val)
	if err != nil {
		respondWithError(w, 400, "Invalid user ID")
		return
	}
	_, err = apiCfg.dbQueries.UpdateMembership(r.Context(), userID)
	if errors.Is(err, sql.ErrNoRows) {
		respondWithError(w, 404, "Failed update membership")
		return
	} else if err != nil {
		respondWithError(w, 500, "Failed update membership")
		return
	}
	fmt.Printf("User with %s upgraded successfully\n", userID)
	w.WriteHeader(204)

}
