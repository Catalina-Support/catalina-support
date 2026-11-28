# Builds the Angular frontend. The result is left in /frontend/dist and the
# builder_frontend service in prod.yml publishes it as an artifact for nginx.
FROM node:24-alpine AS build

WORKDIR /frontend

COPY frontend/package*.json ./
RUN npm ci

COPY frontend/ ./

RUN npm run build
