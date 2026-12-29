export type Direction = "expense" | "income";

export type NavSection = "yearly" | "monthly" | "transactions" | "trips" | "settings";

export interface LedgerSettings {
  id: number;
  bookName: string;
  trackingStartDate: string;
  baseCurrency: string;
  defaultTripCategoryId: number | null;
  updatedAt: string;
}

export interface Category {
  id: number;
  direction: Direction;
  name: string;
  emoji: string;
  color: string;
  sortOrder: number;
  isActive: boolean;
  createdAt: string;
}

export interface Account {
  id: number;
  name: string;
  defaultCurrency: string;
  sortOrder: number;
  isActive: boolean;
  createdAt: string;
}

export interface AuthVerifyResponse {
  authenticated: boolean;
  authRequired: boolean;
  version?: string;
  timezone?: string;
  databaseType?: string;
}

export interface BootstrapData {
  settings: LedgerSettings;
  categories: Category[];
  accounts: Account[];
  meta: AuthVerifyResponse;
}
