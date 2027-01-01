# Ask

Can you review the following logs captured from a mesh of stembot-go agents?


# Synopsis

1. G3 and G4 are producing thousands of "discarding invalid object" warnings. g4 polls against g3. Eventually g3 breaks down and and is inaccesible from g2 and g1. g3 stops resolving shortly there after.


# Log Snippets

2027/01/01 21:22:40 INFO
  agtuuid:              g3
  workers:              2
  socket_host:          0.0.0.0
  socket_port:          8080
  client_control_url:   http://127.0.0.1:8080/control
  log_level_app:        INFO
  log_level_api:        ERROR
  peer_timeout_secs:    60
  peer_refresh_secs:    30
  max_weight:           60
  ticket_timeout_secs:  60
  message_timeout_secs: 60
2027/01/01 21:22:40 INFO starting server addr=0.0.0.0:8080
2027/01/01 21:27:43 WARN discarding invalid object objuuid=afdb0f53-689d-46fb-9bd4-a568d8268cf9 error="object not found: afdb0f53-689d-46fb-9bd4-a568d8268cf9"
2027/01/01 21:27:43 WARN discarding invalid object objuuid=c59e31e9-6ef4-4a9e-a8fe-f2aabf95f194 error="object not found: c59e31e9-6ef4-4a9e-a8fe-f2aabf95f194"
2027/01/01 21:27:43 WARN discarding invalid object objuuid=c9fd2ad1-31a4-4092-b4b9-a3aef06d8352 error="object not found: c9fd2ad1-31a4-4092-b4b9-a3aef06d8352"

2027/01/01 21:22:40 INFO
  agtuuid:              g4
  workers:              2
  socket_host:          0.0.0.0
  socket_port:          8080
  client_control_url:   http://127.0.0.1:8080/control
  log_level_app:        INFO
  log_level_api:        ERROR
  peer_timeout_secs:    60
  peer_refresh_secs:    30
  max_weight:           60
  ticket_timeout_secs:  60
  message_timeout_secs: 60
2027/01/01 21:22:40 INFO starting server addr=0.0.0.0:8080
2027/01/01 21:25:41 WARN discarding invalid object objuuid=3917b35a-1fb6-4cc9-9a62-34adc66b9e2b error="object not found: 3917b35a-1fb6-4cc9-9a62-34adc66b9e2b"
2027/01/01 21:25:41 WARN discarding invalid object objuuid=fdce9972-a7f4-45a4-8931-9a5c96bde29b error="object not found: fdce9972-a7f4-45a4-8931-9a5c96bde29b"
2027/01/01 21:25:41 WARN discarding invalid object objuuid=fdce9972-a7f4-45a4-8931-9a5c96bde29b error="object not found: fdce9972-a7f4-45a4-8931-9a5c96bde29b"
2027/01/01 21:25:41 WARN discarding invalid object objuuid=b09bb6a0-df8b-4dd9-a03f-5c1a4e81d05f error="object not found: b09bb6a0-df8b-4dd9-a03f-5c1a4e81d05f"
2027/01/01 21:25:41 WARN discarding invalid object objuuid=2c7a5d7c-a3c8-47ea-9758-bf90289e50c9 error="object not found: 2c7a5d7c-a3c8-47ea-9758-bf90289e50c9"

g4-1  | 2027/01/01 21:30:23 WARN discarding invalid object objuuid=24e712b3-5cf3-4d25-83d4-d42d826cbd0b error="object not found: 24e712b3-5cf3-4d25-83d4-d42d826cbd0b"
g4-1  | 2027/01/01 21:30:23 WARN discarding invalid object objuuid=5a801674-7b2d-4f25-bb00-716820058904 error="object not found: 5a801674-7b2d-4f25-bb00-716820058904"
g4-1  | 2027/01/01 21:30:23 WARN discarding invalid object objuuid=5a801674-7b2d-4f25-bb00-716820058904 error="object not found: 5a801674-7b2d-4f25-bb00-716820058904"
g4-1  | 2027/01/01 21:30:23 WARN discarding invalid object objuuid=5a801674-7b2d-4f25-bb00-716820058904 error="object not found: 5a801674-7b2d-4f25-bb00-716820058904"
g4-1  | 2027/01/01 21:30:27 ERROR poll error url=http://g3:8080/mpi error="Post \"http://g3:8080/mpi\": EOF"
g4-1  | 2027/01/01 21:30:27 ERROR failed to send to gateway url=http://g3:8080/mpi error="Post \"http://g3:8080/mpi\": EOF"
g4-1  | 2027/01/01 21:30:27 ERROR poll error url=http://g3:8080/mpi error="Post \"http://g3:8080/mpi\": EOF"
g4-1  | 2027/01/01 21:30:27 ERROR poll error url=http://g3:8080/mpi error="Post \"http://g3:8080/mpi\": EOF"
g4-1  | 2027/01/01 21:30:27 ERROR poll error url=http://g3:8080/mpi error="Post \"http://g3:8080/mpi\": EOF"
g4-1  | 2027/01/01 21:30:27 ERROR poll error url=http://g3:8080/mpi error="Post \"http://g3:8080/mpi\": EOF"
g4-1  | 2027/01/01 21:30:27 ERROR poll error url=http://g3:8080/mpi error="Post \"http://g3:8080/mpi\": EOF"
g4-1  | 2027/01/01 21:30:27 ERROR poll error url=http://g3:8080/mpi error="Post \"http://g3:8080/mpi\": EOF"
g4-1  | 2027/01/01 21:30:27 ERROR poll error url=http://g3:8080/mpi error="Post \"http://g3:8080/mpi\": EOF"
g4-1  | 2027/01/01 21:30:27 ERROR poll error url=http://g3:8080/mpi error="Post \"http://g3:8080/mpi\": dial tcp 172.20.0.5:8080: connect: connection refused"
g3-1 exited with code 0
g4-1  | 2027/01/01 21:30:28 ERROR poll error url=http://g3:8080/mpi error="Post \"http://g3:8080/mpi\": dial tcp: lookup g3 on 127.0.0.11:53: server misbehaving"
g2-1  | 2027/01/01 21:30:29 ERROR failed to send to gateway url=http://g3:8080/mpi error="Post \"http://g3:8080/mpi\": dial tcp: lookup g3 on 127.0.0.11:53: server misbehaving"
g2-1  | 2027/01/01 21:30:29 ERROR failed to send to gateway url=http://g3:8080/mpi error="Post \"http://g3:8080/mpi\": dial tcp: lookup g3 on 127.0.0.11:53: server misbehaving"
g2-1  | 2027/01/01 21:30:29 ERROR failed to send to gateway url=http://g3:8080/mpi error="Post \"http://g3:8080/mpi\": dial tcp: lookup g3 on 127.0.0.11:53: server misbehaving"
