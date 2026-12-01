export interface LinkedInSource {
  id: number;
  name: string;
  url: string;
  enabled: boolean;
  version: number;
  last_attempt_at: string | null;
  last_success_at: string | null;
  last_error: string;
  last_jobs: number;
}
