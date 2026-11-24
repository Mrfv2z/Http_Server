Chirpy 🐦

Chirpy is a RESTful API built with Go and PostgreSQL that allows users to create, manage, and retrieve short messages called chirps.

The project implements user authentication, JWT-based authorization, refresh token management, chirp filtering and sorting, and a premium membership system called Chirpy Red.

It was built as a backend development project to explore Go, HTTP servers, relational databases, SQL migrations, authentication, and REST API design.

Features
User Management
User registration with email and password.
Secure password hashing using Argon2id.
User authentication.
Email and password updates.
Unique email address enforcement.
Chirpy Red membership status.
Authentication & Authorization
JWT access tokens signed using HMAC-SHA256.
Access tokens with a one-hour expiration.
Cryptographically generated refresh tokens.
Refresh tokens with a 60-day expiration.
Refresh token revocation.
Protected endpoints using bearer-token authentication.
Ownership verification when deleting chirps.
Chirps
Create chirps with a maximum length of 140 characters.
Automatic profanity filtering.
Retrieve all chirps.
Retrieve chirps by author ID.
Retrieve individual chirps by ID.
Delete chirps.
Sort chirps chronologically in ascending or descending order.
Chirpy Red
Polka webhook integration.
API key authentication for incoming webhooks.
Automatic membership upgrades through the user.upgraded event.
Administration
Static file serving.
File server request metrics.
Development-only database reset endpoint.
Health check endpoint.
Tech Stack
Technology	Purpose
Go	Backend development
PostgreSQL	Relational database
sqlc	Type-safe Go code generation from SQL queries
Goose	Database migrations
net/http	HTTP server and routing
JWT	Access token authentication
Argon2id	Password hashing
UUID	Unique resource identifiers
godotenv	Environment variable loading
Dependencies
github.com/alexedwards/argon2id
github.com/golang-jwt/jwt/v5
github.com/google/uuid
github.com/lib/pq
github.com/joho/godotenv
Getting Started
Prerequisites

Make sure you have the following installed:

Go 1.26.8 or compatible version.
PostgreSQL.
Goose.
sqlc.
Installation

Clone the repository:

bash
git clone <YOUR_REPOSITORY_URL>


Navigate to the project directory:

bash
cd chirpy


Download the Go dependencies:

bash
go mod download

Environment Variables

Create a .env file in the project root:

env
DB_URL=postgres://username:password@localhost:5432/chirpy?sslmode=disable
PLATFORM=dev
SECRET=your_jwt_secret
POLKA_KEY=your_polka_api_key


Environment variables:

Variable	Description
DB_URL	PostgreSQL connection string
PLATFORM	Application environment (dev enables database reset)
SECRET	Secret used to sign JWT access tokens
POLKA_KEY	API key used to authenticate Polka webhooks

Important: Never commit your .env file or expose your secrets publicly.

Database Setup

Create a PostgreSQL database for Chirpy.

For example:

sql
CREATE DATABASE chirpy;


Apply the database migrations using Goose:

bash
goose postgres "$DB_URL" up


The migrations create and modify the following tables:

users
chirps
refresh_tokens

The database uses foreign keys with cascading deletes to maintain referential integrity.

Running the Application

Start the server:

bash
go run .


The application starts an HTTP server on port 8080.

The health check endpoint can be accessed at:

http
GET http://localhost:8080/api/healthz


Expected response:

text
200 OK

API Documentation

All API endpoints are served under localhost:8080.

Health Check
Method	Endpoint	Description
GET	/api/healthz	Check whether the server is running
Users
Method	Endpoint	Authentication	Description
POST	/api/users	Not required	Register a new user
PUT	/api/users	Required	Update email and password
Register a User
http
POST /api/users
Content-Type: application/json


Request:

json
{
  "email": "user@example.com",
  "password": "password123"
}


Returns 201 Created with the newly created user's information.

Update User
http
PUT /api/users
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json


Request:

json
{
  "email": "newemail@example.com",
  "password": "newpassword123"
}


Returns the updated user information.

Authentication
Method	Endpoint	Description
POST	/api/login	Authenticate a user
POST	/api/refresh	Generate a new access token
POST	/api/revoke	Revoke a refresh token
Login
http
POST /api/login
Content-Type: application/json


Request:

json
{
  "email": "user@example.com",
  "password": "password123"
}


Returns the user information, access token, and refresh token.

Refresh Access Token
http
POST /api/refresh
Authorization: Bearer YOUR_REFRESH_TOKEN


Returns a new access token.

Revoke Refresh Token
http
POST /api/revoke
Authorization: Bearer YOUR_REFRESH_TOKEN


Revokes the supplied refresh token.

Returns 204 No Content on success.

Chirps
Method	Endpoint	Authentication	Description
POST	/api/chirps	Required	Create a chirp
GET	/api/chirps	Not required	Retrieve chirps
GET	/api/chirps/{chirpID}	Not required	Retrieve a specific chirp
DELETE	/api/chirps/{chirpID}	Required	Delete a chirp
Create a Chirp
http
POST /api/chirps
Authorization: Bearer YOUR_ACCESS_TOKEN
Content-Type: application/json


Request:

json
{
  "body": "Hello from Chirpy!"
}


Chirps are limited to 140 characters.

The following words are automatically censored:

kerfuffle
sharbert
fornax

Censored words are replaced with ****.

Retrieve All Chirps
http
GET /api/chirps


Returns all chirps in ascending chronological order by default.

Filter Chirps by Author
http
GET /api/chirps?author_id=USER_UUID


Retrieves chirps belonging to a specific user.

If the UUID is invalid, the API returns 400 Bad Request.

If the user does not exist, the API returns 404 Not Found.

If the user exists but has no chirps, the API returns 200 OK with an empty array.

Sort Chirps

The sort query parameter controls the chronological ordering.

Parameter	Ordering
sort=asc	Oldest to newest
sort=desc	Newest to oldest

Example:

http
GET /api/chirps?sort=desc


Filtering and sorting can be combined:

http
GET /api/chirps?author_id=USER_UUID&sort=desc

Retrieve a Specific Chirp
http
GET /api/chirps/CHIRP_UUID


Returns the requested chirp.

Delete a Chirp
http