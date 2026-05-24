export interface OAuthApp {
	id: string;
	name: string;
	tenant_id: string;
	client_id: string;
	user_id: string;
	interval_seconds: number;
	created_at: number;
}

export interface Task {
	id: string;
	app_id: string;
	enabled: boolean;
	last_run_at: number | null;
	created_at: number;
	api_calls_sent: number;
	api_calls_succeeded: number;
	api_calls_failed: number;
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
	running_tasks: string[];
}

export interface StatsResponse {
	failed_api_calls: number;
}

export interface AuthStatus {
	setup_done: boolean;
	logged_in: boolean;
}

export interface AppIntervalConfig {
	app_id: string;
	interval_seconds: number;
}

export interface GlobalConfig {
	selected_api_keys: string[];
	working_weekdays: number[];
	start_hour: number;
	end_hour: number;
	app_intervals: AppIntervalConfig[];
}
