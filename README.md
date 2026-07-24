# TaskFlow - Distributed Task Scheduling Platform

TaskFlow is a distributed task scheduling and execution platform designed to process asynchronous workloads reliably across multiple workers.

The project explores core distributed systems concepts including task queues, worker coordination, concurrency control, fault tolerance, and scalable backend architecture.

> 🚧 This project is currently under active development.

---

## Overview

Modern applications often require background processing for computationally expensive tasks, such as:

- Document processing
- Data analysis pipelines
- AI model inference
- File conversion
- Batch processing jobs

Running these tasks directly inside user-facing application servers can lead to slow responses, resource exhaustion, and poor reliability.

TaskFlow separates task submission from task execution by introducing a distributed worker architecture.

```text
Client
  |
API Server
  |
Task Queue
  |
+----------+----------+----------+
|          |          |          |
Worker 1   Worker 2   Worker N
|          |          |          |
+----------+----------+----------+
           |
      Task Database
```

---

## Goals

The goal of TaskFlow is to build a simplified version of production task execution systems such as:

- Google Cloud Tasks
- Celery
- Kubernetes Jobs

The system focuses on:

- Asynchronous task processing
- Distributed worker execution
- Concurrent task scheduling
- Failure recovery
- Task monitoring
- Scalable backend design

---

## Key Features

### Task Scheduling

- Submit tasks through an API
- Store task metadata and execution status
- Assign pending tasks to available workers

Example task lifecycle:

```text
PENDING
   |
   v
RUNNING
   |
   +----------+
   |          |
SUCCESS     FAILED
              |
              v
          RETRYING
```

### Distributed Worker System

TaskFlow uses multiple workers to execute tasks concurrently.

Workers will:

- Pull tasks from the queue
- Execute assigned workloads
- Report execution status
- Handle execution failures

### Concurrency Control

The system will prevent multiple workers from executing the same task simultaneously through:

- Task locking mechanisms
- Atomic state transitions
- Worker coordination
- Configurable worker concurrency limits

### Fault Tolerance

TaskFlow is designed to handle worker and task failures.

Planned reliability features include:

- Automatic task retries
- Worker heartbeat monitoring
- Task timeout detection
- Failed task recovery
- Reassignment of tasks from unavailable workers

### Monitoring Dashboard

A web dashboard will provide visibility into:

- Task status
- Worker health
- Execution history
- Retry activity
- System performance metrics

---

## Architecture

The planned architecture is:

```text
                 Frontend Dashboard
                         |
                    API Server
                         |
                  Task Scheduler
                         |
                   Message Queue
                         |
        +----------------+----------------+
        |                |                |
     Worker 1         Worker 2         Worker N
        |                |                |
        +----------------+----------------+
                         |
                    PostgreSQL
```

### Core Components

#### API Server

Receives task submissions, validates requests, creates task records, and exposes endpoints for querying task status.

#### Task Scheduler

Coordinates task dispatch, retries, timeouts, and worker assignment.

#### Message Queue

Stores pending work and allows workers to claim tasks asynchronously.

#### Workers

Execute tasks, update execution status, and send heartbeat signals.

#### PostgreSQL

Stores task metadata, execution history, worker state, retry counts, timestamps, and results.

#### Monitoring Dashboard

Displays task activity, worker availability, failures, retries, and performance information.

---

## Technology Stack

### Backend

- Go
- REST APIs

### Database

- PostgreSQL

### Message Queue

- Redis

### Frontend

- React
- TypeScript

### Development and Infrastructure

- Docker
- Docker Compose
- Git
- GitHub Actions

---

## Planned API

### Create a Task

```http
POST /api/tasks
```

Example request:

```json
{
  "type": "sleep",
  "payload": {
    "duration_seconds": 5
  },
  "max_retries": 3
}
```

Example response:

```json
{
  "id": "task_123",
  "status": "PENDING",
  "created_at": "2026-07-24T10:00:00Z"
}
```

### Get Task Status

```http
GET /api/tasks/{task_id}
```

### List Tasks

```http
GET /api/tasks
```

### List Workers

```http
GET /api/workers
```

---

## Task States

TaskFlow will use the following task states:

- `PENDING` - The task is waiting to be assigned.
- `RUNNING` - A worker is currently executing the task.
- `SUCCEEDED` - The task completed successfully.
- `FAILED` - The task failed and no retries remain.
- `RETRYING` - The task failed but is scheduled for another attempt.
- `TIMED_OUT` - The task exceeded its allowed execution time.
- `CANCELLED` - The task was cancelled before completion.

---

## Development Roadmap

### Phase 1 - Core Task Execution

- [ ] Initialize the Go backend
- [ ] Create the task submission API
- [ ] Define the PostgreSQL task schema
- [ ] Add Redis-backed task queuing
- [ ] Build a basic worker service
- [ ] Store and query task status

### Phase 2 - Distributed Workers

- [ ] Support multiple worker processes
- [ ] Add worker registration
- [ ] Implement atomic task claiming
- [ ] Add configurable worker concurrency
- [ ] Prevent duplicate task execution

### Phase 3 - Reliability

- [ ] Add automatic retries
- [ ] Implement exponential backoff
- [ ] Add worker heartbeats
- [ ] Detect unavailable workers
- [ ] Recover abandoned tasks
- [ ] Add task timeout handling

### Phase 4 - Monitoring

- [ ] Build the React dashboard
- [ ] Display task state and execution history
- [ ] Display worker health
- [ ] Track failure and retry metrics
- [ ] Add basic performance benchmarks

### Phase 5 - Testing and Deployment

- [ ] Add unit tests
- [ ] Add integration tests
- [ ] Add Docker Compose configuration
- [ ] Add CI with GitHub Actions
- [ ] Document local setup and architecture decisions

---

## Learning Objectives

Through this project, I aim to develop practical experience with:

- Distributed system design
- Asynchronous processing
- Concurrent programming in Go
- Worker coordination
- Database consistency
- Message queues
- Fault-tolerant system architecture
- Backend observability
- Performance benchmarking

---

## Current Status

The repository currently contains the project design and implementation roadmap.

Development will proceed incrementally, beginning with task submission, queueing, and single-worker execution before adding multiple workers, retries, heartbeat monitoring, and failure recovery.

---

## License

This project is intended for educational and portfolio purposes.
