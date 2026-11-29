.PHONY: deps test test-all-db

deps:
	cd backend && go mod tidy

test:
	cd backend && go vet ./... && go test -race ./...

test-all-db:
	docker compose -f docker-compose.test.yml up -d --wait
	cd backend && \
	TEST_POSTGRES_DSN='postgres://fondasi:fondasi@127.0.0.1:55432/fondasi_test?sslmode=disable' \
	TEST_MYSQL_DSN='fondasi:fondasi@tcp(127.0.0.1:53306)/fondasi_test?parseTime=true&loc=UTC&clientFoundRows=true' \
	TEST_MARIADB_DSN='fondasi:fondasi@tcp(127.0.0.1:53307)/fondasi_test?parseTime=true&loc=UTC&clientFoundRows=true' \
	go test -count=1 -v ./internal/infrastructure/persistence/...; \
	status=$$?; docker compose -f ../docker-compose.test.yml down; exit $$status
