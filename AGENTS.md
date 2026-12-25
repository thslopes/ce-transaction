# AGENTS.md

# Project Engineering Guidelines

## 1. Mission

Build and maintain a robust, maintainable and testable Go REST API.

The mandatory architectural style is Hexagonal Architecture (Ports and Adapters), following Clean Architecture dependency principles and idiomatic Go practices.

Architectural consistency is more important than implementation speed.

Never sacrifice separation of concerns to produce shorter code.

## 2. Architectural Principles

The project MUST follow these principles:

- Dependency Inversion.
- Separation of Concerns.
- Explicit dependency injection.
- High cohesion and low coupling.
- Domain independence from infrastructure.
- Application use cases independent from delivery mechanisms.
- Idiomatic Go.
- Composition Root for dependency wiring.
- Testability through interfaces and dependency injection.

Dependencies MUST point inward:

- Domain MUST NOT depend on Application, adapters or infrastructure.
- Application MAY depend on Domain.
- Inbound and outbound adapters MAY depend on Application and Domain as required.
- Infrastructure and the composition root MAY assemble concrete implementations.
- The composition root is responsible for connecting concrete implementations.

The Domain MUST NOT depend on Application, adapters or infrastructure.

## 3. Layer Responsibilities

### 3.1 Domain

Location: `internal/domain/`

Contains:

- Business entities.
- Value Objects.
- Domain invariants.
- Business rules.
- Domain services when behavior does not naturally belong to a single entity or value object.
- Domain errors.

Rules:

- MUST NOT import Fiber, HTTP, database drivers, ORM libraries or infrastructure packages.
- MUST NOT contain SQL queries.
- MUST NOT know about HTTP requests or responses.
- MUST NOT depend on external delivery mechanisms.
- MUST NOT contain persistence implementation details.
- MUST NOT use infrastructure DTOs.
- MUST enforce business invariants.

Domain logic MUST remain independent of the database and transport protocol.

### 3.2 Application

Location: `internal/application/`

Contains:

- Use Cases.
- Application orchestration.
- Input and output models.
- Application ports.
- Transaction boundaries when required by a use case.

Rules:

- MUST NOT import Fiber or HTTP framework packages.
- MUST NOT execute SQL directly.
- MUST NOT access databases directly.
- MUST NOT depend on concrete infrastructure implementations.
- MUST NOT contain HTTP-specific DTOs.
- MUST NOT contain persistence-specific models.
- MUST coordinate domain behavior through use cases.

Each use case MUST represent a meaningful application operation.

Use cases MUST receive dependencies explicitly through constructors.

Interfaces MUST be defined close to the code that consumes them, following Go's interface design principles.

Do not create interfaces without a concrete need for abstraction, substitution or testing.

### 3.3 Inbound Adapters

Location: `internal/adapter/inbound/`

The HTTP adapter uses Fiber.

Responsibilities:

- Receive HTTP requests.
- Validate transport-level input.
- Deserialize request payloads.
- Translate HTTP DTOs into application input models.
- Invoke application use cases.
- Translate application results into HTTP responses.
- Map application errors to appropriate HTTP status codes.

Rules:

- Handlers MUST remain thin.
- Handlers MUST NOT implement business rules.
- Handlers MUST NOT execute SQL.
- Handlers MUST NOT access repositories directly.
- Handlers MUST NOT instantiate concrete persistence adapters.
- Handlers MUST NOT orchestrate multiple business operations.
- Handlers MUST NOT contain domain decision-making logic.

Handlers MUST communicate with the Application layer through its defined interfaces or use cases.

Fiber context MUST NOT leak into Domain or Application.

Use standard `context.Context` in application operations.

HTTP-specific concerns MUST remain inside the HTTP adapter.

### 3.4 Outbound Adapters

Location: `internal/adapter/outbound/`

Responsibilities:

- Implement application output ports.
- Persist and retrieve data.
- Execute database operations.
- Integrate with external APIs and services.
- Translate infrastructure errors into application-compatible errors where appropriate.

Rules:

- SQL MUST exist only in persistence adapters.
- Database drivers and ORM dependencies MUST remain isolated.
- Persistence models MUST NOT leak into Domain.
- External API clients MUST NOT leak into Domain.
- Adapters MUST implement interfaces defined by their consumers.
- Database-specific behavior MUST remain isolated.

Repositories MUST implement persistence operations, not business rules.

Avoid generic repositories when they obscure domain behavior.

### 3.5 Infrastructure

Location: `internal/infrastructure/`

Responsible for:

- Database connection configuration.
- Logging configuration.
- Environment configuration.
- Infrastructure initialization.
- External client configuration.

Infrastructure MUST NOT become a place for business logic.

### 3.6 Composition Root

Location: `cmd/api/`

The composition root is responsible for:

- Loading configuration.
- Initializing infrastructure.
- Creating concrete adapters.
- Injecting dependencies into use cases.
- Registering HTTP handlers and routes.
- Starting the HTTP server.
- Managing application shutdown.

Concrete implementations MUST be instantiated at the composition root or dedicated initialization functions.

Dependency wiring MUST NOT be scattered throughout the codebase.

## 4. Dependency Injection

- Prefer constructor-based dependency injection.
- Dependencies MUST be explicit.
- Avoid global mutable state.
- Avoid service locators.
- Avoid hidden dependencies.
- Avoid unnecessary dependency injection frameworks.

Do not instantiate repositories or infrastructure clients inside business use cases.

## 5. Data Transfer Objects

Keep transport, application and persistence representations separate when their responsibilities differ.

- HTTP DTOs belong to the inbound HTTP adapter.
- Application input/output models belong to Application.
- Persistence models belong to persistence adapters.
- Domain entities belong to Domain.

Never expose persistence models directly through HTTP responses.

Do not create unnecessary mapping layers when structures are genuinely identical and have the same lifecycle.

## 6. Error Handling

- Use explicit and meaningful errors.
- Define domain errors for business rule violations.
- Define or translate application errors where appropriate.
- Translate errors into HTTP responses only in the HTTP adapter.
- Never expose internal errors, SQL statements or stack traces to API consumers.
- Preserve error wrapping using Go error conventions.
- Use `errors.Is` and `errors.As` where appropriate.

Business errors MUST NOT depend on HTTP status codes.

## 7. Database and Transactions

- Database technology MUST remain replaceable without changing Domain or Application business rules.
- SQL and database-specific queries MUST remain in outbound persistence adapters.
- Transaction boundaries MUST be explicit.
- Use cases MUST control transaction semantics when an operation requires multiple atomic persistence operations.
- Transaction management MUST be implemented through an appropriate abstraction.
- Do not introduce transaction abstractions without a real need.
- Never perform database access from HTTP handlers.

The database technology and driver MUST follow the existing project configuration unless the user explicitly approves a change.

## 8. HTTP and Fiber

Fiber is an inbound adapter, not an architectural foundation.

- Fiber types MUST NOT appear in Domain or Application.
- Handlers MUST focus on HTTP translation and delegation.
- Route registration MUST be separated from business logic.
- Middleware MUST handle cross-cutting HTTP concerns.
- Request validation MUST distinguish transport validation from business invariants.
- Use `context.Context` for application-level cancellation and deadlines.
- Respect the Fiber version and APIs already used by the project.

## 9. Testing Strategy

### Domain tests

- Test business rules and invariants.
- Prefer pure unit tests.
- Do not require a database or HTTP server.

### Application tests

- Test use cases independently.
- Use test doubles for outbound ports.
- Verify orchestration and error handling.
- Do not require real infrastructure.

### Adapter tests

- Test HTTP behavior and status mapping.
- Test serialization and request validation.
- Test persistence implementations against the actual database technology.

### Architecture tests

Enforce architectural boundaries programmatically whenever practical.

At minimum, verify that:

- Domain does not import adapters or infrastructure.
- Application does not import Fiber or persistence packages.
- HTTP handlers do not access database implementations.
- Business logic does not depend on transport types.

Existing tests MUST remain valid unless an intentional behavior change is explicitly approved.

## 10. Go Engineering Standards

- Follow idiomatic Go conventions.
- Run `gofmt` on changed Go files.
- Use meaningful package names.
- Avoid oversized packages.
- Keep functions focused.
- Prefer simple, explicit implementations.
- Handle errors explicitly.
- Avoid unnecessary abstractions and indirection.
- Avoid premature optimization.
- Avoid unnecessary dependencies.
- Use dependency versions compatible with the existing project.
- Run `go vet` and the available linters.

Do not introduce patterns from Java or other languages when a simpler Go idiom exists.

## 11. Mandatory Development Workflow

Before implementing a feature:

1. Inspect the existing architecture.
2. Identify the affected layers.
3. Identify the relevant use case.
4. Identify required ports and adapters.
5. Define the expected tests.
6. Implement without violating dependency boundaries.

After implementation:

1. Run `gofmt`.
2. Run relevant unit tests.
3. Run integration tests when applicable.
4. Run `go vet`.
5. Run available linters.
6. Review architectural boundaries.
7. Report all commands executed and their results.

## 12. Refactoring Rules

When refactoring:

- Preserve existing API contracts unless explicitly authorized.
- Preserve business behavior.
- Avoid unrelated changes.
- Do not remove existing functionality.
- Do not silently change database schemas.
- Do not introduce new frameworks without approval.
- Refactor incrementally.
- Keep the project compiling between meaningful steps.

Before large-scale refactoring, produce an impact analysis and implementation plan.

Do not start large-scale changes without explicit approval.

## 13. Forbidden Practices

The following practices are architectural violations:

- SQL inside HTTP handlers.
- SQL inside Domain.
- SQL inside Application.
- Business rules inside HTTP handlers.
- Business rules inside middleware.
- Direct database access from use cases.
- Fiber context inside Domain or Application.
- Infrastructure dependencies inside Domain.
- Persistence models exposed as API contracts.
- Global mutable repositories or services.
- Hidden dependency creation.
- Circular package dependencies.
- Catch-all service or utility packages containing unrelated logic.

## 14. Unit Testing Standards

Table-Driven Tests MUST be the default pattern for unit tests written in Go.

### Requirements

- Unit tests MUST use table-driven test structures by default.
- Test cases MUST be represented using slices of structs.
- Each test case MUST have a descriptive name.
- Each test case MUST be executed using `t.Run()`.
- Test cases MUST clearly define inputs and expected outputs.
- Error scenarios MUST be covered alongside successful scenarios when relevant.
- Tests MUST verify observable behavior, not implementation details.
- Tests MUST be deterministic and independent.
- Avoid unnecessary test setup and duplicated test logic.
- Follow standard Go testing conventions.

### Recommended Pattern

```go
func TestCalculate(t *testing.T) {
    tests := []struct {
        name    string
        input   int
        want    int
        wantErr bool
    }{
        {
            name:  "valid input",
            input: 10,
            want:  20,
        },
        {
            name:    "invalid input",
            input:   -1,
            wantErr: true,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            got, err := Calculate(tt.input)

            if (err != nil) != tt.wantErr {
                t.Fatalf("unexpected error: %v", err)
            }

            if err != nil {
                return
            }

            if got != tt.want {
                t.Errorf("got %v, want %v", got, tt.want)
            }
        })
    }
}
```

### Additional Rules

- Prefer descriptive test case names that explain the scenario.
- Use `t.Parallel()` only when tests are independent and parallel execution is safe.
- Do not share mutable state between test cases.
- Prefer lightweight fakes and stubs for application ports.
- Do not introduce mocking frameworks without justification.
- Avoid testing private implementation details.
- Keep unit tests independent from databases, HTTP servers and external services.

Exceptions to table-driven tests MUST have a clear justification. The exception does not apply merely because a test has only one case.

## 15. Branch and pull request workflow

- Finish the current work before switching branches. This includes completing validation and ensuring the current pull request is closed.
- A merged pull request counts as closed. If the pull request is awaiting review or a merge decision, stay on the current branch and report what is pending. Close an unmerged pull request only when the user directs you to abandon it.
- Every new work branch requires its own pull request. Push the branch and open a new pull request for that branch as part of the same work.

## 16. Business rules

- Do not create, change, or infer business rules without the user's explicit approval.
- Follow confirmed requirements. If a missing or ambiguous rule affects business behavior, ask the user before implementing that behavior and continue with any independent work.

## 17. Priority

When requirements conflict, follow this priority:

1. Explicit user-approved business requirements.
2. Correctness and preservation of existing business behavior.
3. Architectural boundaries.
4. Security and data integrity.
5. Testability.
6. Maintainability.
7. Performance.
8. Implementation convenience.

If an architectural decision is unclear, explain the trade-offs and ask for clarification rather than silently introducing a new architectural pattern.

If a business rule is unclear or missing, do not infer it. Ask the user for approval and continue with independent work where possible.
