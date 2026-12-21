"use client";

import React, { useEffect, useState } from "react";
import { usePathname, useRouter } from "next/navigation";
import { Sidebar } from "./Sidebar";
import { Header } from "./Header";
import { useAuthStore } from "@/lib/auth-store";
import { isUnavailablePath, useAccess } from "@/lib/access";
import { IdleLogout } from "./IdleLogout";
import { ChangePasswordForm } from "./ChangePassword";

function TopProgressBar() {
  const pathname = usePathname();
  const [loading, setLoading] = useState(false);
  const [progress, setProgress] = useState(0);

  useEffect(() => {
    if (loading) {
      setProgress(100);
      const timer = setTimeout(() => {
        setLoading(false);
        setProgress(0);
      }, 200);
      return () => clearTimeout(timer);
    }
  }, [pathname]);

  useEffect(() => {
    const handleDocumentClick = (e: MouseEvent) => {
      const anchor = (e.target as HTMLElement)?.closest("a");
      if (anchor && anchor.href && !anchor.target && !anchor.download) {
        try {
          const targetUrl = new URL(anchor.href, window.location.href);
          if (
            targetUrl.origin === window.location.origin &&
            targetUrl.pathname !== window.location.pathname
          ) {
            setLoading(true);
            setProgress(35);
          }
        } catch {}
      }
    };

    document.addEventListener("click", handleDocumentClick);
    return () => document.removeEventListener("click", handleDocumentClick);
  }, []);

  useEffect(() => {
    if (!loading) return;
    const interval = setInterval(() => {
      setProgress((prev) => {
        if (prev >= 88) return prev;
        return prev + Math.random() * 12;
      });
    }, 150);
    return () => clearInterval(interval);
  }, [loading]);

  if (!loading && progress === 0) return null;

  return (
    <div className="fixed top-0 left-0 right-0 z-50 h-0.5 pointer-events-none overflow-hidden bg-transparent">
      <div
        className="h-full bg-[#00c875] transition-all duration-200 ease-out shadow-[0_0_8px_#00c875]"
        style={{ width: `${progress}%` }}
      />
    </div>
  );
}

export const AppLayout: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [sidebarOpen, setSidebarOpen] = useState(true);
  const pathname = usePathname();
  const router = useRouter();
  const { isAuthenticated, isLoading, initialize, user } = useAuthStore();
  const access = useAccess();
  const pageAllowed = access.canOpenPath(pathname || "/");

  useEffect(() => {
    initialize();
  }, [initialize]);

  // Default to closed only on small mobile viewports
  useEffect(() => {
    if (typeof window !== "undefined" && window.innerWidth < 768) {
      setSidebarOpen(false);
    }
  }, []);

  useEffect(() => {
    if (!isLoading && !isAuthenticated && pathname !== "/login") {
      router.push("/login");
    }
  }, [isLoading, isAuthenticated, pathname, router]);

  // If on login page, don't show shell
  if (pathname === "/login") {
    return <>{children}</>;
  }

  if (isLoading) {
    return (
      <div className="min-h-screen bg-slate-900 flex items-center justify-center">
        <div className="flex flex-col items-center gap-3">
          <div className="w-10 h-10 border-4 border-emerald-500 border-t-transparent rounded-full animate-spin"></div>
          <p className="text-sm font-medium text-slate-300">Memuat Sistem POS &amp; ERP...</p>
        </div>
      </div>
    );
  }

  // Wajib ganti password (akun baru dari Admin / password lama lemah)
  if ((user as any)?.must_change_password) {
    return (
      <div className="min-h-screen bg-slate-900 flex items-center justify-center p-4">
        <ChangePasswordForm forced />
      </div>
    );
  }

  return (
    <div className="h-screen bg-[#f8fafc] flex text-slate-800 overflow-hidden">
      <TopProgressBar />
      <IdleLogout />

      {/* Mobile overlay */}
      {sidebarOpen && (
        <div
          onClick={() => setSidebarOpen(false)}
          className="fixed inset-0 bg-slate-950/60 backdrop-blur-xs z-30 md:hidden transition-opacity"
        />
      )}

      {/* Persistent Modern Sidebar */}
      <Sidebar isOpen={sidebarOpen} onClose={() => setSidebarOpen(false)} />

      {/* Main content body */}
      <div className={`flex-1 ${sidebarOpen ? "md:pl-52 print:!pl-0" : "pl-0"} flex flex-col h-full min-w-0 transition-[padding] duration-200 ease-in-out overflow-hidden`}>
        <Header onToggleSidebar={() => setSidebarOpen(!sidebarOpen)} />
        <main className="p-1 sm:p-2 flex-1 w-full flex flex-col min-h-0 mx-auto overflow-hidden">
          {isUnavailablePath(pathname || "") ? (
            <div className="flex-1 flex items-center justify-center p-6">
              <div className="max-w-sm text-center bg-white border border-slate-200 rounded-xl p-6 shadow-xs">
                <div className="text-sm font-bold text-slate-800 mb-1">Belum tersedia</div>
                <p className="text-xs text-slate-500 mb-4">Fitur ini belum berfungsi, jadi disembunyikan dari menu.</p>
                <button onClick={() => router.push("/dashboard")} className="px-3 py-1.5 rounded-lg bg-[#00c875] text-white text-xs font-bold">
                  Kembali ke Home
                </button>
              </div>
            </div>
          ) : pageAllowed ? (
            children
          ) : !access.ready ? (
            <div className="flex-1 flex items-center justify-center text-xs text-slate-400">Memeriksa hak akses...</div>
          ) : (
            <div className="flex-1 flex items-center justify-center p-6">
              <div className="max-w-sm text-center bg-white border border-slate-200 rounded-xl p-6 shadow-xs">
                <div className="text-sm font-bold text-slate-800 mb-1">Akses ditolak</div>
                <p className="text-xs text-slate-500 mb-4">
                  Kelompok akses Anda tidak diizinkan membuka halaman <b>{access.moduleForPath(pathname || "")}</b>. Hubungi Administrator bila Anda memerlukannya.
                </p>
                <button onClick={() => router.push("/dashboard")} className="px-3 py-1.5 rounded-lg bg-[#00c875] text-white text-xs font-bold">
                  Kembali ke Home
                </button>
              </div>
            </div>
          )}
        </main>
        {/* Modernized Clean Footer */}
        <footer className="print:hidden py-1 px-3 text-[10px] text-slate-400 border-t border-slate-200/80 bg-white/80 backdrop-blur-xs flex flex-col sm:flex-row sm:items-center sm:justify-between gap-1 shrink-0">
          <span>&copy; {new Date().getFullYear()} LAPAK POS &bull; Sistem Depo, POS, Inventori &amp; Akuntansi Terpadu</span>
          <span className="font-mono text-[9.5px] text-emerald-600 font-semibold bg-emerald-50 px-1.5 py-0.5 rounded border border-emerald-200/60 inline-flex items-center gap-1 self-start sm:self-auto">
            <span className="w-1.5 h-1.5 rounded-full bg-emerald-500 animate-pulse"></span>
            POSTGRESQL CONNECTED
          </span>
        </footer>
      </div>
    </div>
  );
};
