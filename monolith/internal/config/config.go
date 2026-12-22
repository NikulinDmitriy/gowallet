package config

import (
	"net"
	"net/url"
	"os"

	"github.com/DmitriyNikulin/gowallet/monolith/internal/logger"
	"github.com/joho/godotenv"
)

type Config struct {
	DBDSN    string
	RedisURL string
}

func LoadConfig() *Config {
	// load .env file if there is any
	if err := godotenv.Load(); err != nil {
		logger.Log.Info("Warning: .env file not found")
	}

	dsn := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD")),
		Host:   net.JoinHostPort(os.Getenv("DB_HOST"), os.Getenv("DB_PORT")),
		Path:   "/" + os.Getenv("DB_NAME"),
	}
	if sslMode := os.Getenv("DB_SSLMODE"); sslMode != "" {
		dsn.RawQuery = url.Values{"sslmode": {sslMode}}.Encode()
	}
	return &Config{DBDSN: dsn.String(), RedisURL: os.Getenv("REDIS_URL")}
}
