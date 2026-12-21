-include .env

SHA=`git show --quiet --format=format:%H`

build:
	CGO_ENABLED=0 go build -o strautomagically cmd/strautomagically/main.go

build_azure:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w -X main.Version=$(SHA)" -o strautomagically cmd/strautomagically/main.go

lint:
	golangci-lint run

test:
	ENV=test go test -p 8 ./...

coverage:
	ENV=test go test ./... -coverprofile=coverage.out
	go tool cover -func coverage.out

start: build
	ENV=dev func start --custom

run:
	air -c .air.toml

# These use MONGODB_URI and MONGODB_DATABASE from .env. Set ATHLETE_ID to your Strava athlete ID.
DBTOOL = go run ./cmd/dbtool

get-auth-token:
	@$(DBTOOL) get-token $(ATHLETE_ID)

get-last-activity:
	@$(DBTOOL) get-last-activity $(ATHLETE_ID)

# Reads the token JSON from stdin, e.g. make set-auth-token < token.json
set-auth-token:
	@$(DBTOOL) set-token $(ATHLETE_ID)

set-last-activity:
	@$(DBTOOL) set-last-activity $(ATHLETE_ID) $(ACTIVITY_ID)

reset-auth-token:
	@$(DBTOOL) reset-token $(ATHLETE_ID)

reset-last-activity:
	@$(DBTOOL) reset-last-activity $(ATHLETE_ID)

# Copies the token and last activity from Redis. Needs redis-cli and REDIS_URL.
copy-from-redis:
	@echo GET strava_auth_token | redis-cli -u ${REDIS_URL} --no-auth-warning | $(DBTOOL) set-token $(ATHLETE_ID)
	@$(DBTOOL) set-last-activity $(ATHLETE_ID) \
		"$$(echo GET strava_activity | redis-cli -u ${REDIS_URL} --no-auth-warning)"

# Really not sure which of these get things working, but it should produce something like:
# {
#   "clientId": "...",
#   "clientSecret": "...",
#   "subscriptionId": "...",
#   "tenantId": "...",
#   "activeDirectoryEndpointUrl": "https://login.microsoftonline.com",
#   "resourceManagerEndpointUrl": "https://management.azure.com/",
#   "activeDirectoryGraphResourceId": "https://graph.windows.net/",
#   "sqlManagementEndpointUrl": "https://management.core.windows.net:8443/",
#   "galleryEndpointUrl": "https://gallery.azure.com/",
#   "managementEndpointUrl": "https://management.core.windows.net/"
# }
# Set this in AZURE_RBAC_CREDENTIALS in GitHub Actions secrets - we only need the first 4 fields.
new-azure-creds:
	az ad sp create-for-rbac --name "Strautomagically" --role contributor \
    --scopes /subscriptions/${AZURE_SUBSCRIPTION_ID}/resourceGroups/strautomagically/providers/Microsoft.Web/sites/strautomagically \
		--years 5 --json-auth \
		| jq '{clientId, clientSecret, subscriptionId, tenantId}'

# az ad sp create-for-rbac --name "Strautomagically" --role contributor \
#   --scopes /subscriptions/${AZURE_SUBSCRIPTION_ID}/resourceGroups/strautomagically

