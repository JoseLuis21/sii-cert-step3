# Build stage
FROM golang:1.25-alpine AS builder

WORKDIR /app

# Install build dependencies
RUN apk add --no-cache git build-base libxml2-dev libxslt-dev

# Copy go mod files
COPY go.mod go.sum* ./

# Download dependencies
RUN go mod tidy

# Copy the entire source code
COPY . .

# Build the application
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o stage3 ./cmd/stage3

# Final stage
FROM alpine:latest

WORKDIR /app

ARG XMLSEC_VERSION=1.3.7

# Install runtime dependencies
RUN apk add --no-cache bash openssl ca-certificates libxml2 libxslt libltdl wget curl \
	&& apk add --no-cache --virtual .xmlsec-build-deps \
	build-base autoconf automake libtool pkgconf libxml2-dev libxslt-dev openssl-dev zlib-dev \
	&& cd /tmp \
	&& curl -fL "https://github.com/lsh123/xmlsec/releases/download/${XMLSEC_VERSION}/xmlsec1-${XMLSEC_VERSION}.tar.gz" -o "xmlsec1-${XMLSEC_VERSION}.tar.gz" \
	&& tar -xzf "xmlsec1-${XMLSEC_VERSION}.tar.gz" \
	&& cd "xmlsec1-${XMLSEC_VERSION}" \
	&& ./configure --prefix=/usr/local --with-openssl \
	&& make -j"$(nproc)" \
	&& make install \
	&& /usr/local/bin/xmlsec1 --version \
	&& cd / \
	&& rm -rf "/tmp/xmlsec1-${XMLSEC_VERSION}" "/tmp/xmlsec1-${XMLSEC_VERSION}.tar.gz" \
	&& apk del .xmlsec-build-deps

# Copy the binary from builder
COPY --from=builder /app/.env .
COPY --from=builder /app/stage3 .


# Run the application
CMD ["./stage3"]
