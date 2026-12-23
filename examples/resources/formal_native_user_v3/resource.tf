variable "analytics_admin_password" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "formal_resource" "db" {
  name       = "analytics-postgres"
  hostname   = "analytics.internal"
  technology = "postgres"
  port       = 5432

  native_users_v3_enabled = true
}

# Username and password, read from an environment variable on the connector.
resource "formal_native_user_v3" "basic" {
  resource_id = formal_resource.db.id
  label       = "admin"

  basic {
    username = "app_admin"
    password {
      environment_variable = "ANALYTICS_ADMIN_PASSWORD"
    }
  }
}

# Username and password, with the password read from AWS Secrets Manager by the
# connector using its own IAM role. gcp_secret { name = ... } and
# azure_secret { url = ... } work the same way for GCP Secret Manager and Azure Key Vault.
resource "formal_native_user_v3" "basic_secret_manager" {
  resource_id = formal_resource.db.id
  label       = "admin-secret-manager"

  basic {
    username = "app_admin"
    password {
      secret_manager {
        aws_secret {
          arn = "arn:aws:secretsmanager:us-east-1:123456789012:secret:analytics-admin-AbCdEf:password::"
        }
      }
    }
  }
}

# Username and password, with the password passed as a write-only value so it
# never lands in Terraform state. Increment literal_wo_version to rotate it.
resource "formal_native_user_v3" "basic_write_only" {
  resource_id = formal_resource.db.id
  label       = "admin-write-only"

  basic {
    username = "app_admin"
    password {
      literal_wo         = var.analytics_admin_password
      literal_wo_version = 1
    }
  }
}

# The client's own credentials, sent as is to the Resource.
resource "formal_native_user_v3" "passthrough" {
  resource_id = formal_resource.db.id
  label       = "passthrough"

  passthrough {}
}

# AWS IAM, inheriting the role from the connector's environment.
resource "formal_native_user_v3" "aws_iam" {
  resource_id = formal_resource.db.id
  label       = "iam"

  aws_iam {
    username = "app_iam"
  }
}

resource "formal_resource" "api" {
  name       = "billing-api"
  hostname   = "billing.internal"
  technology = "http"
  port       = 443

  native_users_v3_enabled = true
}

resource "formal_native_user_v3" "bearer_token" {
  resource_id = formal_resource.api.id
  label       = "service-account"

  http_bearer {
    header = "Authorization"
    token {
      environment_variable = "BILLING_API_TOKEN"
    }
  }
}

# HTTP multi-field, request body, and path injection. Body targets overwrite
# only values the client already sent.
resource "formal_native_user_v3" "http_body" {
  resource_id = formal_resource.api.id
  label       = "oauth-client"

  http {
    field {
      form_field {
        key = "client_secret"
        value {
          environment_variable = "OAUTH_CLIENT_SECRET"
        }
      }
    }

    field {
      json_path {
        key = "$.auth.client_secret"
        value {
          environment_variable = "OAUTH_CLIENT_SECRET"
        }
      }
    }

    field {
      path {
        segment = "{bot_token}"
        routes  = ["/{bot_token}/sendMessage", "/{bot_token}/getUpdates"]
        value {
          environment_variable = "BOT_TOKEN"
        }
      }
    }
  }
}

# Credentials resolved at connection time by a hook running on the connector,
# for example to mint short-lived credentials from a secrets manager.
resource "formal_native_user_v3" "from_hook" {
  resource_id = formal_resource.db.id
  label       = "dynamic"

  hook {
    output_type               = "basic"
    allowlisted_env_variables = ["FORMAL_ENV_USER", "FORMAL_ENV_PASSWORD"]
    code                      = <<-TYPESCRIPT
      export default async function (_input, env) {
        return {
          username: env.FORMAL_ENV_USER,
          password: env.FORMAL_ENV_PASSWORD,
        };
      }
    TYPESCRIPT
  }
}

# A hook that receives secret manager references as its fourth argument,
# resolved by the connector before the hook runs.
resource "formal_native_user_v3" "from_hook_with_secrets" {
  resource_id = formal_resource.db.id
  label       = "dynamic-with-secrets"

  hook {
    output_type = "basic"

    secret {
      name = "DB_PASSWORD"
      gcp_secret {
        name = "projects/analytics/secrets/db-password/versions/latest"
      }
    }

    code = <<-TYPESCRIPT
      export default async function (_input, _env, _cache, secrets) {
        return {
          username: "app_admin",
          password: secrets.DB_PASSWORD,
        };
      }
    TYPESCRIPT
  }
}

# The requesting user's linked upstream account token, sent as a bearer token.
# The Resource must link upstream accounts through formal_resource_oauth_settings.
resource "formal_resource_oauth_settings" "api" {
  resource_id = formal_resource.api.id
}

resource "formal_native_user_v3" "linked_account" {
  resource_id = formal_resource_oauth_settings.api.resource_id
  label       = "linked-account"

  linked_http_bearer {
    header = "Authorization"
  }
}
