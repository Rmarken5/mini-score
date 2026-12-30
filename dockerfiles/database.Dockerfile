# PostgreSQL image used for local development and compose.
# Matches the defaults expected by the service and scheduler env vars.
FROM postgres:15.3

ENV POSTGRES_USER=user \
    POSTGRES_PASSWORD=password \
    POSTGRES_DB=postgres

EXPOSE 5432
