# syntax=docker/dockerfile:1
#
# The web image serves TWO apps from one nginx and one port: the game at / and the back
# office at /admin/. Both are npm workspaces, so this image is built from the REPOSITORY
# ROOT (see docker-compose.yml): it installs from the root lockfile, then builds each app.
# Dockerfile.dockerignore, next to this file, keeps the rest of the repository out of the
# build context.

FROM node:22-alpine AS build
WORKDIR /src

# Manifests first, so a source-only change does not reinstall the dependencies.
COPY package.json package-lock.json ./
COPY apps/web/package.json apps/web/
COPY apps/backoffice/package.json apps/backoffice/
RUN npm ci --workspace @ontheboard/web --workspace @ontheboard/backoffice

COPY apps/web apps/web
COPY apps/backoffice apps/backoffice
# Empty by default: nginx below proxies /v1 to the API, so the game is same-origin and
# needs no absolute API URL (and no CORS). The back office has no such setting at all: it
# is always same-origin.
ARG VITE_API_URL=""
ENV VITE_API_URL=$VITE_API_URL
RUN npm run build --workspace @ontheboard/web
RUN npm run build --workspace @ontheboard/backoffice

FROM nginx:1.27-alpine
COPY --from=build /src/apps/web/dist /usr/share/nginx/html
# The back office lives under /admin/ (its build is told so: base in its vite config).
COPY --from=build /src/apps/backoffice/dist /usr/share/nginx/html/admin
COPY apps/web/nginx.conf /etc/nginx/conf.d/default.conf
EXPOSE 80
