FROM --platform=$BUILDPLATFORM golang:1.26.2-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS=linux
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/connector .
FROM alpine:3.20
COPY --from=build /out/connector /app
COPY LICENSE THIRD_PARTY_NOTICES.md /usr/share/licenses/onvif/
COPY licenses/ /usr/share/licenses/onvif/dependencies/
USER 10001:10001
EXPOSE 9001
ENTRYPOINT ["/app"]
