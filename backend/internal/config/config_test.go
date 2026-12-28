package config

import "testing"

func TestConfigValidate_ProductionRules(t *testing.T) {
	validSecret := "prod_jwt_secret_that_is_at_least_32_characters_long"

	cases := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{
			name: "valid production config",
			cfg: Config{
				Environment:   "production",
				JWTSecret:     validSecret,
				MongoURI:      "mongodb+srv://cluster.example.net/voxpop",
				RedisAddress:  "redis.example.net:6379",
				FrontendURL:   "https://voxpop.example.com",
				MongoDatabase: "voxpop",
			},
			wantErr: false,
		},
		{
			name: "rejects localhost mongo in production",
			cfg: Config{
				Environment:  "production",
				JWTSecret:    validSecret,
				MongoURI:     "mongodb://localhost:27017",
				RedisAddress: "redis.example.net:6379",
				FrontendURL:  "https://voxpop.example.com",
			},
			wantErr: true,
		},
		{
			name: "rejects non-https frontend in production",
			cfg: Config{
				Environment:  "production",
				JWTSecret:    validSecret,
				MongoURI:     "mongodb+srv://cluster.example.net/voxpop",
				RedisAddress: "redis.example.net:6379",
				FrontendURL:  "http://voxpop.example.com",
			},
			wantErr: true,
		},
		{
			name: "allows localhost in development",
			cfg: Config{
				Environment:  "development",
				JWTSecret:    validSecret,
				MongoURI:     "mongodb://localhost:27017",
				RedisAddress: "localhost:6379",
				FrontendURL:  "http://localhost:3000",
			},
			wantErr: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() error = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}
