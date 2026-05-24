package logger

import (
	"os"
	"time"

	"github.com/sirupsen/logrus"
)

var log *logrus.Logger

func init() {
	log = logrus.New()
	log.SetFormatter(&logrus.JSONFormatter{
		TimestampFormat: time.RFC3339Nano,
		PrettyPrint:     false,
	})
	log.SetOutput(os.Stdout)
	log.SetLevel(logrus.InfoLevel)
}

func SetLevel(level string) {
	switch level {
	case "debug":
		log.SetLevel(logrus.DebugLevel)
	case "info":
		log.SetLevel(logrus.InfoLevel)
	case "warn":
		log.SetLevel(logrus.WarnLevel)
	case "error":
		log.SetLevel(logrus.ErrorLevel)
	default:
		log.SetLevel(logrus.InfoLevel)
	}
}

func WithRequestID(requestID string) *logrus.Entry {
	return log.WithField("request_id", requestID)
}

func WithContext(fields map[string]interface{}) *logrus.Entry {
	return log.WithFields(fields)
}

func Debug(msg string, args ...interface{}) {
	log.Debugf(msg, args...)
}

func Info(msg string, args ...interface{}) {
	log.Infof(msg, args...)
}

func Warn(msg string, args ...interface{}) {
	log.Warnf(msg, args...)
}

func Error(msg string, args ...interface{}) {
	log.Errorf(msg, args...)
}

func Fatal(msg string, args ...interface{}) {
	log.Fatalf(msg, args...)
}

func DebugField(msg string, fields map[string]interface{}) {
	log.WithFields(fields).Debug(msg)
}

func InfoField(msg string, fields map[string]interface{}) {
	log.WithFields(fields).Info(msg)
}

func WarnField(msg string, fields map[string]interface{}) {
	log.WithFields(fields).Warn(msg)
}

func ErrorField(msg string, fields map[string]interface{}) {
	log.WithFields(fields).Error(msg)
}
