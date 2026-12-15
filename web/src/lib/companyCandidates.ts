export type CandidateStatus = 'imported' | 'needs_research' | 'reviewed' | 'ignored';
export interface CompanyCandidate {
  id: number; name_key: string; display_name: string; status: CandidateStatus; notes: string;
  version: number; board_id: number | null; linkedin_source_id: number | null; facebook_source_id: number | null;
  reviewed_by: number | null; reviewed_at: string | null; updated_at: string;
  input_rows?: number; website_host_count?: number; shared_host?: boolean;
}
export interface CompanyImportInput { filename: string; csv: string }
export interface CompanyImportPreview {
  filename: string; hash: string; format: string; rows: number; groups: number;
  existing_groups: number; new_groups: number; without_url: number; url_review: number;
  conflicting_domains: number; already_imported: boolean; import_id: number;
}
export interface CompanyInputRow {
  id: number; import_id: number; row_number: number; original_name: string; district: string;
  raw_fields: Record<string, string>; urls: string[]; website_hosts: string[];
  filename: string; content_hash: string; format: string;
}
export interface CompanySourceReference { kind: string; id: number; name: string; url: string; state: string; provider: string; board: string; region: string }
export interface CompanyReviewInput {
  display_name: string; status: CandidateStatus; notes: string; expected_version: number;
  source_kind: string; source_id: number;
}
export interface CompanyCandidateDetail {
  data: CompanyCandidate; rows: CompanyInputRow[]; references: CompanySourceReference[];
  shared_candidates: { id: number; display_name: string; status: CandidateStatus }[];
  events: { id: number; actor_id: number | null; version: number; snapshot: Record<string, unknown>; created_at: string }[];
  meta: { next_cursor: number };
}
export interface CompanyCandidatePage { data: CompanyCandidate[]; meta: { next_cursor: number } }
export interface CompanySourceImport {
  id: number; filename: string; content_hash: string; format: string; row_count: number; imported_by: number | null; created_at: string;
}

// Imported URLs are evidence, never trusted markup or executable navigation.
export function companyEvidenceHref(raw: string): string | undefined {
  try {
    const u = new URL(raw);
    return ['https:', 'http:'].includes(u.protocol) && !u.username && !u.password && !Array.from(raw).some(c => c.charCodeAt(0) < 32 || c.charCodeAt(0) === 127) ? u.href : undefined;
  } catch { return undefined; }
}

export interface CompanyDiscovery {
  candidate_id: number; display_name: string; state: string; reason: string; collection_state?: string; next_attempt_at?: string;
  automatic: boolean; attempts: number; board_id: number | null; checked_at: string | null;
  evidence: { visited?: string[]; hiring_urls?: string[]; active?: number; closed?: number; input?: { company: string; url: string }; checks?: string[] };
}
export interface CompanyDiscoveryPage {
  data: CompanyDiscovery[]; counts: { state: string; total: number }[]; meta: { next_cursor: number };
}
