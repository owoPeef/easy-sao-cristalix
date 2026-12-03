package main

import (
	"context"
	"net/url"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type mongoRecord struct {
	ID         string    `bson:"_id"`
	DedupeKey  string    `bson:"dedupeKey"`
	Kind       string    `bson:"kind"`
	OccurredAt time.Time `bson:"occurredAt"`
	Player     string    `bson:"player,omitempty"`
	Item       string    `bson:"item,omitempty"`
	Message    string    `bson:"message"`
	Source     string    `bson:"source"`
	StoredAt   time.Time `bson:"storedAt"`
}

type mongoWorker struct {
	connects chan string
	records  chan mongoRecord
	statuses chan string
	stop     chan struct{}
	done     chan struct{}
}

func newMongoWorker() *mongoWorker {
	w := &mongoWorker{
		connects: make(chan string, 1),
		records:  make(chan mongoRecord, 4096),
		statuses: make(chan string, 1),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}
	go w.run()
	return w
}

func (w *mongoWorker) Connect(uri string) {
	select {
	case w.connects <- uri:
	default:
		select {
		case <-w.connects:
		default:
		}
		w.connects <- uri
	}
}

func (w *mongoWorker) Enqueue(record mongoRecord) {
	select {
	case w.records <- record:
	case <-w.stop:
	}
}

func (w *mongoWorker) Status() (string, bool) {
	select {
	case s := <-w.statuses:
		return s, true
	default:
		return "", false
	}
}

func (w *mongoWorker) Close() {
	close(w.stop)
	select {
	case <-w.done:
	case <-time.After(2 * time.Second):
	}
}

func (w *mongoWorker) setStatus(s string) {
	select {
	case w.statuses <- s:
	default:
		select {
		case <-w.statuses:
		default:
		}
		select {
		case w.statuses <- s:
		default:
		}
	}
}

func (w *mongoWorker) run() {
	defer close(w.done)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	var client *mongo.Client
	var collection *mongo.Collection
	var pending []mongoRecord
	var lastURI string
	var retryAt time.Time

	disconnect := func() {
		if client == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = client.Disconnect(ctx)
		cancel()
		client, collection = nil, nil
	}

	write := func(r mongoRecord) error {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		doc := bson.M{
			"dedupeKey":  r.DedupeKey,
			"kind":       r.Kind,
			"occurredAt": r.OccurredAt,
			"item":       r.Item,
			"message":    r.Message,
			"source":     r.Source,
			"storedAt":   time.Now().UTC(),
		}
		_, err := collection.UpdateOne(ctx, bson.M{"_id": r.ID}, bson.M{
			"$set":         bson.M{"player": r.Player},
			"$setOnInsert": doc,
		}, options.Update().SetUpsert(true))
		return err
	}

	flush := func() {
		if collection == nil || len(pending) == 0 {
			return
		}
		left := pending[:0]
		for _, r := range pending {
			if err := write(r); err != nil {
				left = append(left, r)
				w.setStatus("MongoDB: ошибка записи, повторяю отправку")
			}
		}
		pending = left
		if len(pending) == 0 {
			w.setStatus("MongoDB подключена • очередь синхронизирована")
		}
	}

	connect := func(uri string) {
		if strings.TrimSpace(uri) == "" {
			lastURI = ""
			retryAt = time.Time{}
			disconnect()
			w.setStatus("MongoDB отключена")
			return
		}
		lastURI = uri
		disconnect()
		retryAt = time.Now().Add(15 * time.Second)
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		candidate, err := mongo.Connect(ctx, options.Client().ApplyURI(uri).SetServerSelectionTimeout(8*time.Second))
		if err == nil {
			err = candidate.Ping(ctx, nil)
		}
		if err != nil {
			if candidate != nil {
				_ = candidate.Disconnect(context.Background())
			}
			w.setStatus("MongoDB: не удалось подключиться — проверь URI и доступность сервера")
			return
		}
		client = candidate
		database := databaseFromURI(uri)
		collection = client.Database(database).Collection("log_events")
		_, err = collection.Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys:    bson.D{{Key: "dedupeKey", Value: 1}},
			Options: options.Index().SetUnique(true).SetName("dedupeKey_unique"),
		})
		if err != nil {
			disconnect()
			w.setStatus("MongoDB: не удалось создать индекс уникальности")
			return
		}
		w.setStatus("MongoDB подключена • загружаю очередь")
		flush()
		if len(pending) == 0 {
			w.setStatus("MongoDB подключена • данные синхронизированы")
		}
	}

	for {
		select {
		case uri := <-w.connects:
			connect(uri)
		case record := <-w.records:
			if collection == nil {
				pending = append(pending, record)
				continue
			}
			if err := write(record); err != nil {
				pending = append(pending, record)
				w.setStatus("MongoDB: ошибка записи, повторяю отправку")
			}
		case now := <-ticker.C:
			if collection == nil && lastURI != "" && !now.Before(retryAt) {
				connect(lastURI)
			} else if collection != nil {
				flush()
			}
		case <-w.stop:
			disconnect()
			return
		}
	}
}

func databaseFromURI(uri string) string {
	u, err := url.Parse(uri)
	if err == nil {
		if name, unescapeErr := url.PathUnescape(strings.Trim(u.Path, "/")); unescapeErr == nil && name != "" {
			return name
		}
	}
	return "easysao"
}
