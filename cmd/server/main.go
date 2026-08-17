package main

import (
	"log"
	"net/http"

	"ceramic-glaze-retention/internal/httpapi"
	"ceramic-glaze-retention/internal/service"
	"ceramic-glaze-retention/internal/store"
)

func main() {
	memStore := store.NewMemoryStore()
	svc := service.NewService(memStore)
	handler := httpapi.NewHandler(svc)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	log.Println("陶瓷釉料留样追踪服务启动，监听 :8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatal(err)
	}
}
