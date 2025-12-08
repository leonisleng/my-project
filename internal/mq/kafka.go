package mq

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/segmentio/kafka-go"
	"go.uber.org/zap"

	"my-project/internal/config"
)

// Producer is a Kafka producer
type Producer struct {
	writers map[string]*kafka.Writer
	logger  *zap.Logger
}

// Consumer is a Kafka consumer
type Consumer struct {
	reader  *kafka.Reader
	logger  *zap.Logger
	handler MessageHandler
}

// MessageHandler is a function that handles Kafka messages
type MessageHandler func(ctx context.Context, message *kafka.Message) error

// Message represents a Kafka message to be published
type Message struct {
	Key   string
	Value interface{}
}

var producer *Producer

// InitProducer initializes the Kafka producer
func InitProducer(cfg *config.KafkaConfig, logger *zap.Logger) (*Producer, error) {
	producer = &Producer{
		writers: make(map[string]*kafka.Writer),
		logger:  logger,
	}

	// 为每个 topic 创建 writer
	for name, topic := range cfg.Topics {
		writer := &kafka.Writer{
			Addr:         kafka.TCP(cfg.Brokers...),
			Topic:        topic,
			Balancer:     &kafka.LeastBytes{},
			BatchSize:    100,
			BatchTimeout: 10 * time.Millisecond,
			RequiredAcks: kafka.RequireOne,
			Async:        false,
		}
		producer.writers[name] = writer
	}

	return producer, nil
}

// GetProducer returns the global producer instance
func GetProducer() *Producer {
	return producer
}

// Publish publishes a message to a topic
func (p *Producer) Publish(ctx context.Context, topicName string, msg Message) error {
	writer, ok := p.writers[topicName]
	if !ok {
		return fmt.Errorf("unknown topic: %s", topicName)
	}

	value, err := json.Marshal(msg.Value)
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	kafkaMsg := kafka.Message{
		Key:   []byte(msg.Key),
		Value: value,
		Time:  time.Now(),
	}

	if err := writer.WriteMessages(ctx, kafkaMsg); err != nil {
		p.logger.Error("failed to publish message",
			zap.String("topic", topicName),
			zap.String("key", msg.Key),
			zap.Error(err),
		)
		return fmt.Errorf("failed to publish message: %w", err)
	}

	p.logger.Debug("message published",
		zap.String("topic", topicName),
		zap.String("key", msg.Key),
	)

	return nil
}

// PublishBatch publishes multiple messages to a topic
func (p *Producer) PublishBatch(ctx context.Context, topicName string, messages []Message) error {
	writer, ok := p.writers[topicName]
	if !ok {
		return fmt.Errorf("unknown topic: %s", topicName)
	}

	kafkaMessages := make([]kafka.Message, len(messages))
	for i, msg := range messages {
		value, err := json.Marshal(msg.Value)
		if err != nil {
			return fmt.Errorf("failed to marshal message %d: %w", i, err)
		}
		kafkaMessages[i] = kafka.Message{
			Key:   []byte(msg.Key),
			Value: value,
			Time:  time.Now(),
		}
	}

	if err := writer.WriteMessages(ctx, kafkaMessages...); err != nil {
		return fmt.Errorf("failed to publish messages: %w", err)
	}

	p.logger.Debug("batch messages published",
		zap.String("topic", topicName),
		zap.Int("count", len(messages)),
	)

	return nil
}

// Close closes all producers
func (p *Producer) Close() error {
	for name, writer := range p.writers {
		if err := writer.Close(); err != nil {
			p.logger.Error("failed to close kafka writer",
				zap.String("topic", name),
				zap.Error(err),
			)
		}
	}
	return nil
}

// NewConsumer creates a new Kafka consumer
func NewConsumer(cfg *config.KafkaConfig, topic string, logger *zap.Logger) *Consumer {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        cfg.Brokers,
		GroupID:        cfg.GroupID,
		Topic:          topic,
		MinBytes:       10e3, // 10KB
		MaxBytes:       10e6, // 10MB
		CommitInterval: time.Second,
		StartOffset:    kafka.LastOffset,
	})

	return &Consumer{
		reader: reader,
		logger: logger,
	}
}

// SetHandler sets the message handler
func (c *Consumer) SetHandler(handler MessageHandler) {
	c.handler = handler
}

// Start starts consuming messages
func (c *Consumer) Start(ctx context.Context) error {
	if c.handler == nil {
		return fmt.Errorf("message handler not set")
	}

	c.logger.Info("starting kafka consumer",
		zap.String("topic", c.reader.Config().Topic),
		zap.String("group", c.reader.Config().GroupID),
	)

	for {
		select {
		case <-ctx.Done():
			c.logger.Info("stopping kafka consumer")
			return ctx.Err()
		default:
			msg, err := c.reader.FetchMessage(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				c.logger.Error("failed to fetch message", zap.Error(err))
				continue
			}

			if err := c.handler(ctx, &msg); err != nil {
				c.logger.Error("failed to handle message",
					zap.String("topic", msg.Topic),
					zap.Int("partition", msg.Partition),
					zap.Int64("offset", msg.Offset),
					zap.Error(err),
				)
				// 根据业务需求决定是否继续
				continue
			}

			if err := c.reader.CommitMessages(ctx, msg); err != nil {
				c.logger.Error("failed to commit message",
					zap.String("topic", msg.Topic),
					zap.Int("partition", msg.Partition),
					zap.Int64("offset", msg.Offset),
					zap.Error(err),
				)
			}
		}
	}
}

// Close closes the consumer
func (c *Consumer) Close() error {
	return c.reader.Close()
}
