##############################################
# Stage 1 — Build the Go binary
##############################################
FROM golang:1.26.2-alpine AS build

# alpine-sdk provides gcc + musl-dev required by go-sqlite3 (CGO)
RUN apk add --no-cache alpine-sdk

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=1 GOOS=linux go build \
    -ldflags="-w -s" \
    -o main cmd/api/main.go


##############################################
# Stage 2 — Minimal production image for Go
##############################################
FROM alpine:3.23.4 AS prod

# ca-certificates: needed for any outbound TLS calls from the app
# tzdata: needed for correct time.Now() timezone handling
RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app
COPY --from=build /app/main ./main

# Port is read from the PORT env variable passed by docker-compose
EXPOSE 8080
CMD ["./main"]


##############################################
# Stage 3 — Build the React frontend
##############################################
FROM node:25.9.0 AS frontend_builder

WORKDIR /frontend

COPY frontend/package*.json ./
RUN npm install

COPY frontend/. .

# VITE_API_URL is injected at *build time* so the Vite proxy target is baked in.
# docker-compose sets this to http://app:<PORT> so calls go to the backend container.
ARG VITE_API_URL=http://localhost:8080
ENV VITE_API_URL=${VITE_API_URL}

RUN npm run build


##############################################
# Stage 4 — Serve the built frontend
##############################################
FROM nginx:stable-alpine AS frontend

# Copy the built assets to the nginx html directory
COPY --from=frontend_builder /frontend/dist /usr/share/nginx/html

# Copy the custom nginx configuration
COPY frontend/nginx.conf /etc/nginx/conf.d/default.conf

EXPOSE 5173
CMD ["nginx", "-g", "daemon off;"]
