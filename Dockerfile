FROM node:22-alpine AS frontend
WORKDIR /src
COPY package*.json ./
RUN npm ci --include=dev
COPY frontend ./frontend
COPY vite.config.js ./
RUN npm run build

FROM golang:1.25-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY backend ./backend
RUN CGO_ENABLED=0 go build -trimpath -o /admin-console ./backend

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 console
WORKDIR /app
COPY --from=frontend /src/frontend/dist ./frontend/dist
COPY --from=backend /admin-console ./admin-console
USER console
ENV LISTEN_HOST=0.0.0.0 PORT=4010
EXPOSE 4010
ENTRYPOINT ["/app/admin-console"]
