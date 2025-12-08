package provider

import (
	"go.uber.org/zap"

	"my-project/internal/config"
	"my-project/internal/mq"
)

// NewKafkaProducer creates a new Kafka producer
func NewKafkaProducer(cfg *config.Config, logger *zap.Logger) (*mq.Producer, error) {
	return mq.InitProducer(&cfg.Kafka, logger)
}
