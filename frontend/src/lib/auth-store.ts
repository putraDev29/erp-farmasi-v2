import { create } from "zustand";
import { clearPersistedFilters } from "./navigation";
import { API_BASE_URL } from "./api";

export interface UserSession {
  id: string;
  username: string;
  full_name: string;
  email: string;
  roles: string[];
  permissions?: string[];
  company_id: string;
  branch_id: string;
  company?: any;
  branch?: any;
  /** Owner: boleh membuka semua unit usaha (PBF & Apotek) dan semua cabang */
  is_owner?: boolean;
}

interface AuthState {
  token: string | null;
  user: UserSession | null;
  isAuthenticated: boolean;
  isLoading: boolean;
  setAuth: (token: string, user: UserSession) => void;
  logout: () => void;
  initialize: () => void;
}

export const useAuthStore = create<AuthState>((set) => ({
  token: null,
  user: null,
  isAuthenticated: false,
  isLoading: true,
  // Token tidak lagi disimpan di browser: sesi ada di cookie HttpOnly. Argumen pertama dipertahankan agar pemanggil lama tetap jalan.
  setAuth: (_token: string, user: UserSession) => {
    if (typeof window !== "undefined") {
      localStorage.removeItem("token");
      localStorage.setItem("user", JSON.stringify(user));
    }
    set({ token: null, user, isAuthenticated: true, isLoading: false });
  },
  logout: () => {
    if (typeof window !== "undefined") {
      // Akhiri sesi di server (tidak menunggu jawaban)
      const legacy = localStorage.getItem("token");
      try {
        fetch(`${API_BASE_URL}/auth/logout`, { method: "POST", credentials: "include", headers: legacy ? { Authorization: `Bearer ${legacy}` } : {}, keepalive: true }).catch(() => {});
      } catch {
        /* abaikan */
      }
      localStorage.removeItem("token");
      localStorage.removeItem("user");
      localStorage.removeItem("branch_view");
      clearPersistedFilters();
    }
    set({ token: null, user: null, isAuthenticated: false, isLoading: false });
    if (typeof window !== "undefined") {
      window.location.replace("/login");
    }
  },
  initialize: () => {
    if (typeof window !== "undefined") {
      const legacy = localStorage.getItem("token");
      const userStr = localStorage.getItem("user");
      if (userStr) {
        try {
          const user = JSON.parse(userStr);
          set({ token: null, user, isAuthenticated: true, isLoading: false });
          // Sesi lama: pindahkan token dari localStorage ke cookie HttpOnly (server memasangnya), lalu hapus
          if (legacy) {
            fetch(`${API_BASE_URL}/auth/me`, { credentials: "include", headers: { Authorization: `Bearer ${legacy}` } })
              .catch(() => {})
              .finally(() => localStorage.removeItem("token"));
          }
          return;
        } catch (e) {
          localStorage.removeItem("token");
          localStorage.removeItem("user");
        }
      }
    }
    set({ token: null, user: null, isAuthenticated: false, isLoading: false });
  },
}));
