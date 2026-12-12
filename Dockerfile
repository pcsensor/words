FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod main.go main_test.go words.json pronunciation.json ./
COPY web/ ./web/
RUN go test ./... && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /ciyu . && mkdir /data

FROM scratch
COPY --from=build /ciyu /ciyu
COPY --from=build --chown=10001:10001 /data /data
USER 10001:10001
ENV ADDR=:8080 DATA_DIR=/data
EXPOSE 8080
ENTRYPOINT ["/ciyu"]
