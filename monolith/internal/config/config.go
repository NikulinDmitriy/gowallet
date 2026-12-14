package config

import (
	"log"
	"os"
	
	"github.com/joho/godotenv"
)

type Config struct {
	DBDSN string
}

func LoadConfig() *Config {
	// load .env file if there is any
	if err := godotenv.Load(); err != nil {
		log.Println("Warning: .env file not found")
	}
	
	dsn := os.Getenv("DB_USER") + ":" +
		os.Getenv("DB_PASSWORD") + "@tcp(" + os.Getenv("DB_HOST") +
		":" + os.Getenv("DB_PORT") + ")/" +
		os.Getenv("DB_NAME") + "?parseTime=true"
	return &Config{DBDSN: dsn}
}
