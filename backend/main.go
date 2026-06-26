package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/bwmarrin/snowflake"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var coll *mongo.Collection
var node *snowflake.Node

func main() {
	// Configuration from environment
	mongoURI := getenv("MONGO_URI", "mongodb://localhost:27017")
	dbName := getenv("MONGO_DB", "urlshortener")
	collName := getenv("MONGO_COLLECTION", "urls")
	nodeID := getenvInt64("SNOWFLAKE_NODE", 1)
	addr := getenv("ADDR", ":8080")

	// Initialize Snowflake node
	var err error
	node, err = snowflake.NewNode(nodeID)
	if err != nil {
		log.Fatalf("failed to create snowflake node: %v", err)
	}

	// Connect to MongoDB
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	clientOpts := options.Client().ApplyURI(mongoURI)
	client, err := mongo.Connect(ctx, clientOpts)
	if err != nil {
		log.Fatalf("failed to connect to mongo: %v", err)
	}
	if err = client.Ping(ctx, nil); err != nil {
		log.Fatalf("failed to ping mongo: %v", err)
	}
	coll = client.Database(dbName).Collection(collName)

	// HTTP routes
	http.HandleFunc("/shorten", shortenHandler)
	http.HandleFunc("/r/", redirectHandler) // match prefix /r/
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	log.Printf("listening on %s", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatalf("http server error: %v", err)
	}
}

func shortenHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct{
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.URL == "" {
		http.Error(w, "url is required", http.StatusBadRequest)
		return
	}

	id := node.Generate()
	short := encodeBase62(uint64(id.Int64()))
	doc := bson.M{
		"_id": short,
		"url": req.URL,
		"created_at": time.Now(),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := coll.InsertOne(ctx, doc); err != nil {
		http.Error(w, "failed to store url", http.StatusInternalServerError)
		log.Printf("insert error: %v", err)
		return
	}
	resp := map[string]string{
		"id": id.String(),
		"short": short,
		"short_url": fmt.Sprintf("%s/r/%s", publicBaseURL(r), short),
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func redirectHandler(w http.ResponseWriter, r *http.Request) {
	// Expect path like /r/{id}
	p := strings.TrimPrefix(r.URL.Path, "/r/")
	if p == "" || p == "/" {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	id := strings.Trim(p, "/")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var doc struct{
		URL string `bson:"url"`
	}
	err := coll.FindOne(ctx, bson.M{"_id": id}).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		http.Error(w, "not found", http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		log.Printf("find error: %v", err)
		return
	}
	http.Redirect(w, r, doc.URL, http.StatusFound)
}

// encodeBase62 encodes a uint64 into a base62 string.
func encodeBase62(u uint64) string {
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	if u == 0 {
		return "0"
	}
	b := make([]byte, 0, 11)
	for u > 0 {
		rem := u % 62
		b = append([]byte{alphabet[rem]}, b...)
		u = u / 62
	}
	return string(b)
}

func getenv(key, def string) string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return v
}

func getenvInt64(key string, def int64) int64 {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	var n int64
	_, err := fmt.Sscan(v, &n)
	if err != nil {
		return def
	}
	return n
}

// publicBaseURL attempts to build a base URL for short links using request Host and scheme.
func publicBaseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	host := r.Host
	if host := os.Getenv("PUBLIC_HOST"); host != "" {
		host = host
	}
	return fmt.Sprintf("%s://%s", scheme, host)
}
