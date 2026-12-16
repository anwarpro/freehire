export interface FacebookSource {
  id: number;
  name: string;
  url: string;
  enabled: boolean;
  collection_method?: 'apify' | 'external';
  version: number;
  last_attempt_at: string | null;
  last_success_at: string | null;
  last_error: string;
  last_jobs: number;
  last_posts: number;
  last_unreadable: number;
  last_run_id: string;
}

export interface FacebookCollectionSettings {
  provider: 'apify' | 'external';
  configured: boolean;
  message: string;
  max_posts: number;
  max_charge_usd: number;
  interval_hours: number;
}
export interface FacebookSourceList {
  data: FacebookSource[];
  meta: FacebookCollectionSettings;
}
