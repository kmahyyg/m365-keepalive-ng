export interface OAuthApp {
	id: string;
	name: string;
	tenant_id: string;
	client_id: string;
	user_id: string;
	created_at: number;
}

export interface Task {
	id: string;
	app_id: string;
	api_key: string;
	cron_expr: string;
	enabled: boolean;
	last_run_at: number | null;
	created_at: number;
}

export interface CatalogEntry {
	key: string;
	description: string;
	endpoint_template: string;
	permission: string;
	method: string;
	is_complex: boolean;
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
	next_runs: Record<string, number>;
}

export interface StatsResponse {
	failed_api_calls: number;
}

export interface AuthStatus {
	setup_done: boolean;
	logged_in: boolean;
}
