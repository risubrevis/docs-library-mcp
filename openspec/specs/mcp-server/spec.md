# mcp-server Specification

## Purpose

Exposes documentation libraries to MCP clients so agents can discover libraries and retrieve relevant sections over Streamable HTTP, with an equivalent stdio mode served from the same database.

## Requirements

### Requirement: MCP over Streamable HTTP transport
The server MUST expose the MCP protocol over Streamable HTTP at the /mcp endpoint. Client requests MUST arrive as POSTs whose Accept header includes both application/json and text/event-stream, and the server MUST respond with JSON or an SSE stream. The first exchange MUST be the MCP initialize handshake.

#### Scenario: Initialize handshake over HTTP
- **WHEN** a client POSTs an initialize request to /mcp with Accept: application/json, text/event-stream
- **THEN** the server completes the handshake, negotiating the protocol version and capabilities, and responds with JSON or an SSE stream

#### Scenario: Response delivered over the streamable transport
- **WHEN** a client sends any subsequent request to /mcp with both JSON and SSE accepted
- **THEN** the server responds as JSON or an SSE stream without altering tool behavior

### Requirement: Session lifecycle on the HTTP transport
The server MUST identify established MCP sessions via the Mcp-Session-Id header and MUST terminate a session when the client sends a DELETE to /mcp carrying that session identifier. Requests referencing a terminated or unknown session MUST be rejected.

#### Scenario: Session identifier issued by the server
- **WHEN** a client completes the initialize handshake
- **THEN** the server provides a session identifier that the client includes as the Mcp-Session-Id header on subsequent requests

#### Scenario: Session terminated by DELETE
- **WHEN** the client sends a DELETE to /mcp with its active session identifier
- **THEN** the session is terminated and the identifier can no longer be used

### Requirement: search_libraries returns active libraries as a compact list
The search_libraries tool MUST return active libraries as a compact list containing id, name, version, description, and active section count. An empty query MUST return all active libraries; a non-empty query MUST match only libraries whose id, name, description, or tags match, and MUST never return inactive libraries.

#### Scenario: Empty query returns all active libraries
- **WHEN** search_libraries is called without a query
- **THEN** every active library is returned with id, name, version, description, and active section count

#### Scenario: Non-empty query filters by searchable fields
- **WHEN** search_libraries is called with a non-empty query
- **THEN** only active libraries whose id, name, description, or tags match the query are returned

#### Scenario: Inactive libraries are never returned
- **WHEN** a query matches a library that has been deactivated
- **THEN** that library is not included in the results

### Requirement: query_docs returns relevance-ranked Markdown sections
The query_docs tool MUST return the sections of the requested library that best match the query, ordered by relevance with the most relevant sections first. Each returned section MUST be formatted as Markdown and identified by its breadcrumb and section_id.

#### Scenario: Matching sections with breadcrumbs
- **WHEN** query_docs is called with a valid library_id and a query
- **THEN** the matching sections are returned as Markdown in relevance order, each carrying its breadcrumb and section_id

#### Scenario: Default amount of results
- **WHEN** query_docs is called without a limit
- **THEN** at most 5 sections are returned

### Requirement: query_docs output respects the max_chars budget
The query_docs tool MUST constrain returned content to the requested max_chars, defaulting to 6000. When combined section content would exceed the budget, the output MUST be truncated to fit and MUST carry an explicit indicator that content was cut off.

#### Scenario: Output fits the budget
- **WHEN** the combined matching-section content is smaller than max_chars
- **THEN** all matching sections are returned in full

#### Scenario: Output exceeding the budget is truncated
- **WHEN** the combined matching-section content exceeds max_chars
- **THEN** the response is truncated to fit the budget and explicitly indicates truncation

### Requirement: query_docs limit parameter is bounded
The query_docs tool MUST accept an optional limit on the number of returned sections with a default of 5 and a maximum of 10. A requested limit above the maximum MUST be clamped to the maximum instead of producing an error.

#### Scenario: Large limit is clamped
- **WHEN** query_docs is called with a limit greater than 10
- **THEN** at most 10 sections are returned and no error is raised

### Requirement: query_docs rejects unknown or inactive libraries with guidance
The query_docs tool MUST return a descriptive error, instead of any results, when the requested library_id is non-existent or refers to a deactivated library, and the error MUST suggest calling search_libraries to find valid libraries.

#### Scenario: Non-existent library_id
- **WHEN** query_docs is called with a library_id that does not exist
- **THEN** an error is returned that suggests using search_libraries

#### Scenario: Deactivated library
- **WHEN** query_docs is called with a library_id that has been deactivated
- **THEN** an error is returned that suggests using search_libraries and no section content is revealed

### Requirement: stdio mode serves the same tools from the same database
The server MUST support an equivalent stdio execution mode that serves the same MCP tools over stdin and stdout against the same database, with tool behavior identical to the HTTP transport.

#### Scenario: Same tools available over stdio
- **WHEN** the server runs in stdio mode
- **THEN** clients can invoke search_libraries and query_docs and observe the same results, limits, and error behavior as over HTTP
