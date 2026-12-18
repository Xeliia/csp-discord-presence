package preview

import (
	"bufio"
	"os"
	"strings"
)

// LoadEnvFile parses simple KEY=VALUE pairs from path. Missing files return an
// empty map and no error so callers can fall back to process environment variables.
func LoadEnvFile(path string) (map[string]string, error) {
	values := make(map[string]string)
	if strings.TrimSpace(path) == "" {
		return values, nil
	}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return values, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		val := strings.TrimSpace(v)
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		values[key] = val
	}
	return values, scanner.Err()
}

// ConfigFromEnv builds and validates a Config using process environment
// variables first, falling back to values loaded from envPath.
func ConfigFromEnv(envPath string) (Config, error) {
	fileVals, err := LoadEnvFile(envPath)
	if err != nil {
		return Config{}, err
	}
	lookup := func(key string) string {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
		return strings.TrimSpace(fileVals[key])
	}

	cfg := Config{
		URL:       lookup("CSP_SUPABASE_URL"),
		SecretKey: lookup("CSP_SUPABASE_SECRET_KEY"),
		Bucket:    lookup("CSP_SUPABASE_BUCKET"),
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
