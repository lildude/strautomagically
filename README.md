# Strautomagically

Webhook endpoint that runs on Azure Functions to do stuff automagically to my Strava activities as they appear.
Inspired by [Klimat][klimat], [Strautomator][strautomator] and [Summit Bag][summitbag]]

## 🚧 WIP 🚧

This is very much WIP and it more of a tinker tool to help me learn Go with a purpose.
There's no guarantee, yet, that any of the info below is accurate of this even works.
As such I've disabled issues and I'm not taking PRs.
Feel free to fork and tinker for your own purposes.
If I spot a fork and find something I like that you've done, I will pinch it 😜.

## Usage

### Prerequisites

You will need to create an API application in [your settings on Strava][strava-api-settings] and take note of the client ID and secret.
If you are running this locally, you will need to set the callback domain to `localhost:8080`, or your ngrok URL if you want to use [ngrok][ngrok].
The app stores Strava tokens, the last processed activity per athlete, and summit elevation in Azure Cosmos DB for MongoDB. Use MongoDB locally.
Optional: If you want to add weather information to your entries, you will need to register for a free [OpenWeather][openweathermap] account and obtain an API key.

### Running Locally

Use the Go version declared in [go.mod](go.mod). Run `go env -w GOTOOLCHAIN=auto` locally so Go downloads the required toolchain when your installed version is older. The dev container enables this automatically; rebuild it after changing its configuration. Tests and deployment in GitHub Actions also use this version, and Renovate proposes updates to keep it current.

1. Start a local MongoDB instance, for example `docker run --rm -p 127.0.0.1:27017:27017 -v strautomagically-mongo:/data/db mongo:7`.
2. Create a `.env` file and set the following:
   - `STRAVA_CLIENT_ID` & `STRAVA_CLIENT_SECRET` to the values from Strava
   - `STRAVA_REDIRECT_URI` to the callback domain you registered followed by `/auth`, eg `http://localhost:8080/auth`
   - `STRAVA_CALLBACK_URI` to the same domain as you registered followed by `/webhook` eg `http://localhost:8080/webhook`
   - `STRAVA_VERIFY_TOKEN` to any random unique string
   - `MONGODB_URI` to `mongodb://127.0.0.1:27017` for local MongoDB.
   - Optional: `MONGODB_DATABASE` to override the default `strautomagically` database.
   - Optional: `DISABLE_SIGNUP=true` to disable the Connect link and OAuth signup.
   - Optional: `OWM_API_KEY` to the OpenWeather API key.
3. Copy those same settings to `local.settings.json` as it makes it easy to set these in the Azure Functions configuration.
4. Configure your rules in the `update.go` file. I plan to move this out to a better place in future.
5. Install [`azure-functions-core-tools`](https://learn.microsoft.com/en-us/azure/azure-functions/functions-run-local):
   ```shell
   brew tap azure/functions && \
   brew trust azure/functions && \
   brew install azure-functions-core-tools@4
   ```
6. Run `make start`, then visit `/start` and choose **Connect** to authorize the application with Strava.
7. Go for a run.

Run `TEST_MONGODB_URI=mongodb://127.0.0.1:27017 make test` to include integration tests. They create and drop temporary databases. Without `TEST_MONGODB_URI`, the database integration cases are skipped.

### Deployment

1. Create the Azure Functions app...
  - in the Azure portal:
    <details><summary>How to set up a custom handler Azure Function</summary>
    <p>

    Start by searching for Function App in the Azure Portal and click Create.
    The important settings for this are below, other settings you can use default or your own preferences.

    [Basic]

    1. Publish: Code
    2. Runtime stack: Custom Handler
    3. Version: custom

    [Hosting]

    1. Operating System: Linux
    2. Plan type: Consumption (Serverless)

    </p>
    </details>

    ... or ...
    
  - in [VSCode][]
  
2. Create an [Azure Cosmos DB for MongoDB account][cosmos-mongodb] (RU-based, API version 6.0 or newer; not the NoSQL API). In each database, create unsharded `athletes` and `summits` collections. Run `db.summits.createIndex({ athlete_id: 1, year: 1, type: 1 })` in `mongosh` for yearly totals. Use a single write region and Session or Strong consistency for read-after-write totals.
3. Create an Azure Service Principal for RBAC for the deployment credentials. Follow [these][azure-sp] instructions. Set `MONGODB_URI` and `MONGODB_DATABASE` on **both** slots as deployment slot settings, with separate databases for staging and production. Use the Cosmos DB connection string from Azure, not the local URI. Keep TLS enabled. The app disables retryable writes for Cosmos DB compatibility.
4. Deploy using your preferred method - either manually from the Azure Functions extension in VSCode or using the GitHub workflow by merging a PR into `main` or pushing directly to main.
5. After cutover, open `/start` and authorize each athlete again before processing their webhooks. Existing Redis or Postgres records are not imported. Summit totals start with activities processed by the new deployment. Keep the old datastore and its settings for rollback; writes made to Cosmos DB are not copied back.
6. Go for a run.

[klimat]: https://klimat.app/
[strautomator]: https://strautomator.com
[summitbag]: https://summitbag.com
[strava-api-settings]: https://www.strava.com/settings/api
[ngrok]: https://ngrok.com/
[cosmos-mongodb]: https://learn.microsoft.com/en-us/azure/cosmos-db/mongodb/quickstart-dotnet
[openweathermap]: https://openweathermap.org
[vscode]: https://learn.microsoft.com/en-us/azure/azure-functions/create-first-function-vs-code-other?tabs=go%2Clinux#create-the-function-app-in-azure
[azure-sp]: https://github.com/Azure/functions-action/blob/d4e7f5d24dc958f6904ffd095fe5033d474abe49/README.md#using-azure-service-principal-for-rbac-as-deployment-credential