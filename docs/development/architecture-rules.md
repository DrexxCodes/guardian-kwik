# Architecture rules

1. CLI commands cannot access databases directly.
2. Application services cannot depend on HTTP handlers.
3. Storage implementations must implement interfaces.
4. PocketBase (and any database) must remain behind repository interfaces.
5. Guardian and Kwik must remain independently buildable.
6. Package ecosystem adapters must be isolated.
7. No giant files.
8. No circular package dependencies.
9. No global mutable state unless explicitly justified.
10. Security-sensitive operations require dedicated services (`auth.Authorizer`, `safepath`, `zipex`).

Dependency direction: cmd, application, domain, interfaces, infrastructure. Use constructor injection, typed errors and DTOs separate from domain and record types.
