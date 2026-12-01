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

export interface LinkedInCollectionSettings {
  provider: 'apify' | 'direct';
  configured: boolean;
  message: string;
  max_posts: number;
  max_charge_usd: number;
  interval_hours: number;
}
export interface LinkedInSourceList {
  data: LinkedInSource[];
  meta: LinkedInCollectionSettings;
}
