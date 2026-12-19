import type { Category } from './generated/contracts';

// Homepage focus, using the existing job-category vocabulary. General HR,
// finance, supply-chain and unclassified work must not fill these twelve slots.
export const HOME_TECH_CATEGORIES = [
  'software_engineering', 'backend', 'frontend', 'fullstack', 'mobile',
  'devops', 'sre', 'network_engineering', 'it_support',
  'data_engineering', 'data_science', 'data_analytics', 'ml_ai', 'ai_engineering',
  'qa', 'security', 'hardware', 'embedded', 'blockchain', 'architecture',
  'design', 'solutions_engineering', 'developer_relations', 'technical_writing',
] as const satisfies readonly Category[];

export const HOME_COMMERCIAL_CATEGORIES = ['sales', 'marketing'] as const satisfies readonly Category[];
