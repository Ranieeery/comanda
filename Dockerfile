FROM node:26-alpine AS web
WORKDIR /src
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web .
RUN npm run build

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/dist web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/comanda ./cmd/comanda

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/comanda /comanda
ENV ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["/comanda"]
