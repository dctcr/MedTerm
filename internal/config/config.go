package config

import "os"

type Config struct {
	FHIRBaseURL     string
	FHIRBearerToken string

	DBPath string
}

func Load() Config {
	base := getenv("MEDTERM_FHIR_BASE_URL", "https://tx.fhir.org/r4")
	token := os.Getenv("MEDTERM_FHIR_BEARER")

	dbPath := getenv("MEDTERM_DB_PATH", "medterm.db")

	return Config{
		FHIRBaseURL:     base,
		FHIRBearerToken: token,
		DBPath:          dbPath,
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
