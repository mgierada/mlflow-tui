# mlflow-tui

Read-only terminal UI for browsing MLflow runs and artifacts behind AWS Cognito.

```sh
make run
```

## Configuration

Loaded from the environment, falling back to `.env` (real env wins).

| Variable | Required | Notes |
|---|---|---|
| `MLFLOW_TRACKING_URI` | yes | |
| `MLFLOW_COGNITO_USERNAME` / `MLFLOW_COGNITO_PASSWORD` | yes | `USER_PASSWORD_AUTH` flow |
| `MLFLOW_CLIENT_ID` | yes | Cognito app client |
| `MLFLOW_CLIENT_SECRET` | no | sends `SECRET_HASH` when set |
| `MLFLOW_AWS_REGION` | yes | |
| `MLFLOW_COGNITO_ENDPOINT` | no | override IDP URL |
| `MLFLOW_TUI_TOKEN_TYPE` | no | `id` (default) or `access` bearer token |
| `MLFLOW_TUI_METRICS` | no | default `mAP,precision,recall` |
| `MLFLOW_TUI_MODEL_PATH` | no | default `a_model` → `runs:/<id>/a_model` |
| `MLFLOW_TUI_PAGE_SIZE` | no | default 50 |

The token is fetched at startup, cached for the session, and re-fetched shortly before expiry.

## Behaviour

- One tab per active experiment; runs load lazily per tab, one page at a time as you scroll.
- `/` filter: fuzzy subsequence match on run name (`ydet` → `run_name ILIKE '%y%d%e%t%'`),
  done server-side so pagination stays correct. A `runs:/<id>/…` URI or bare run id matches exactly.
- `s`/`S`: server-side `order_by`; newest first by default.
- Model column shows registered model versions created from the run.
- `?` shows all keybindings.
