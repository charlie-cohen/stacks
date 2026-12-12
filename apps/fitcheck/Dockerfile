FROM golang:1.24-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /fitcheck .

FROM scratch
COPY --from=build /fitcheck /fitcheck
EXPOSE 8080
USER 65534:65534
ENTRYPOINT ["/fitcheck"]
