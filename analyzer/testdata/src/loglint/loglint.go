package loglint

import (
	"context"
	"log/slog"

	"go.uber.org/zap"
)

func sample(ctx context.Context, logger *slog.Logger, z *zap.Logger, sugar *zap.SugaredLogger, password string, apiKey string, token string) {
	slog.Info("Starting server")                       // want `log message must start with a lowercase letter`
	slog.Error("ошибка подключения")                   // want `log message must be in English only`
	logger.Warn("server started!!!")                   // want `log message must not contain special characters or emoji`
	logger.Info("user password: " + password)          // want `log entry may contain sensitive data`
	logger.ErrorContext(ctx, "Failed to connect")      // want `log message must start with a lowercase letter`
	z.Info("Server started")                           // want `log message must start with a lowercase letter`
	sugar.Infow("request complete", "api_key", apiKey) // want `log entry may contain sensitive data`
	sugar.Infof("token %s", token)                     // want `log entry may contain sensitive data`
}
