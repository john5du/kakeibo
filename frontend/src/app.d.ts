/// <reference types="vite/client" />

interface Window {
  __kakeiboTheme?: string;
}

interface ImportMetaEnv {
  readonly VITE_API_BASE?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
