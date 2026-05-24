export interface OAuthApp {
	id: string;
	name: string;
	tenant_id: string;
	client_id: string;
	user_id: string;
	created_at: string;
}

export interface Task {
	id: string;
	app_id: string;
	api_key: string;
	cron_expr: string;
	enabled: boolean;
	last_run_at: string | null;
	created_at: string;
}

export interface CatalogEntry {
	key: string;
	description: string;
	endpoint_template: string;
	permission: string;
}

export interface LogEntry {
	id: number;
	ts: number;
	level: 'info' | 'error';
	event_type: string;
	payload: string;
}

export interface LogsResponse {
	entries: LogEntry[];
	total: number;
	page: number;
	limit: number;
}

export interface StatusResponse {
	next_runs: Record<string, string>;
}

export interface AuthStatus {
	setup_done: boolean;
	logged_in: boolean;
}
