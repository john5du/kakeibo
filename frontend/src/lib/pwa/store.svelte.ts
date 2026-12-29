export type ServiceWorkerStatus = "unsupported" | "insecure" | "dev" | "registering" | "ready" | "error";

export interface BeforeInstallPromptEvent extends Event {
  readonly platforms: string[];
  readonly userChoice: Promise<{ outcome: "accepted" | "dismissed"; platform: string }>;
  prompt: () => Promise<void>;
}

const UPDATE_CHECK_MIN_INTERVAL_MS = 30 * 60 * 1000;

function detectStandalone(): boolean {
  if (typeof window === "undefined") return false;
  const nav = window.navigator as Navigator & { standalone?: boolean };
  if (nav.standalone === true) return true;
  if (typeof window.matchMedia === "function") {
    return (
      window.matchMedia("(display-mode: standalone)").matches ||
      window.matchMedia("(display-mode: minimal-ui)").matches
    );
  }
  return false;
}

function detectIOS(): boolean {
  if (typeof window === "undefined") return false;
  const ua = window.navigator.userAgent || "";
  if (/iPad|iPhone|iPod/i.test(ua)) return true;
  return window.navigator.platform === "MacIntel" && window.navigator.maxTouchPoints > 1;
}

class PWAStore {
  online = $state<boolean>(typeof navigator === "undefined" ? true : navigator.onLine);
  standalone = $state<boolean>(detectStandalone());
  isIOS = $state<boolean>(detectIOS());
  secureContext = $state<boolean>(typeof window === "undefined" ? true : Boolean(window.isSecureContext));
  canInstall = $state<boolean>(false);
  swStatus = $state<ServiceWorkerStatus>("unsupported");
  updateAvailable = $state<boolean>(false);
  updateDismissed = $state<boolean>(false);
  checkingUpdate = $state<boolean>(false);
  applyingUpdate = $state<boolean>(false);

  private initialized = false;
  private deferredPrompt: BeforeInstallPromptEvent | null = null;
  private registration: ServiceWorkerRegistration | null = null;
  private waitingWorker: ServiceWorker | null = null;
  private lastUpdateCheckAt = 0;
  private reloadingForUpdate = false;

  init() {
    if (this.initialized || typeof window === "undefined") return;
    this.initialized = true;

    this.online = navigator.onLine;
    this.standalone = detectStandalone();
    this.isIOS = detectIOS();
    this.secureContext = Boolean(window.isSecureContext);

    window.addEventListener("online", () => {
      this.online = true;
    });
    window.addEventListener("offline", () => {
      this.online = false;
    });

    if (typeof window.matchMedia === "function") {
      const mql = window.matchMedia("(display-mode: standalone)");
      const syncStandalone = () => {
        this.standalone = detectStandalone();
      };
      mql.addEventListener("change", syncStandalone);
    }

    window.addEventListener("beforeinstallprompt", (event) => {
      event.preventDefault();
      this.deferredPrompt = event as BeforeInstallPromptEvent;
      this.canInstall = true;
    });

    window.addEventListener("appinstalled", () => {
      this.deferredPrompt = null;
      this.canInstall = false;
      this.standalone = true;
    });

    void this.registerServiceWorker();
  }

  private async registerServiceWorker() {
    if (typeof window === "undefined" || !("serviceWorker" in navigator)) {
      this.swStatus = "unsupported";
      return;
    }
    if (!import.meta.env.PROD) {
      this.swStatus = "dev";
      return;
    }
    if (!window.isSecureContext) {
      this.swStatus = "insecure";
      return;
    }

    this.swStatus = "registering";
    try {
      const registration = await navigator.serviceWorker.register("/sw.js", {
        scope: "/",
        updateViaCache: "none"
      });
      this.registration = registration;
      this.swStatus = "ready";
      this.lastUpdateCheckAt = Date.now();

      if (registration.waiting && navigator.serviceWorker.controller) {
        this.markUpdateAvailable(registration.waiting);
      }

      registration.addEventListener("updatefound", () => {
        const installing = registration.installing;
        if (!installing) return;
        installing.addEventListener("statechange", () => {
          if (installing.state === "installed" && navigator.serviceWorker.controller) {
            this.markUpdateAvailable(installing);
          }
        });
      });

      navigator.serviceWorker.addEventListener("controllerchange", () => {
        if (!this.reloadingForUpdate) return;
        window.location.reload();
      });

      document.addEventListener("visibilitychange", () => {
        if (document.visibilityState !== "visible") return;
        if (Date.now() - this.lastUpdateCheckAt < UPDATE_CHECK_MIN_INTERVAL_MS) return;
        void this.checkForUpdate();
      });
    } catch {
      this.swStatus = "error";
    }
  }

  private markUpdateAvailable(worker: ServiceWorker) {
    this.waitingWorker = worker;
    this.updateAvailable = true;
    this.updateDismissed = false;
  }

  promptInstall = async (): Promise<"accepted" | "dismissed" | "unavailable"> => {
    if (!this.deferredPrompt) return "unavailable";
    const promptEvent = this.deferredPrompt;
    this.deferredPrompt = null;
    this.canInstall = false;
    try {
      await promptEvent.prompt();
      const { outcome } = await promptEvent.userChoice;
      if (outcome === "accepted") {
        this.standalone = true;
      }
      return outcome;
    } catch {
      return "dismissed";
    }
  };

  checkForUpdate = async (): Promise<boolean> => {
    if (!this.registration || this.checkingUpdate) return false;
    this.checkingUpdate = true;
    this.lastUpdateCheckAt = Date.now();
    try {
      await this.registration.update();
      if (this.registration.waiting && navigator.serviceWorker.controller) {
        this.markUpdateAvailable(this.registration.waiting);
        return true;
      }
      return this.updateAvailable;
    } catch {
      return false;
    } finally {
      this.checkingUpdate = false;
    }
  };

  applyUpdate = () => {
    const worker = this.waitingWorker ?? this.registration?.waiting ?? null;
    if (!worker) {
      window.location.reload();
      return;
    }
    this.applyingUpdate = true;
    this.reloadingForUpdate = true;
    worker.postMessage({ type: "SKIP_WAITING" });
  };

  dismissUpdate = () => {
    this.updateDismissed = true;
  };
}

const pwaStore = new PWAStore();

export function usePWA() {
  pwaStore.init();
  return pwaStore;
}
