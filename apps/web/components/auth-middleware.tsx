"use client";

import { useEffect, useState } from "react";
import { useRouter, usePathname } from "next/navigation";
import { isAuthenticated } from "@/lib/helper";

export function AuthMiddleware({ children }: { children: React.ReactNode }) {
  const router = useRouter();
  const pathname = usePathname();
  const isLogin = pathname === "/login";
  const [signedIn, setSignedIn] = useState<boolean | null>(null);

  useEffect(() => {
    const authenticated = isAuthenticated();
    setSignedIn(authenticated);
    if (authenticated === isLogin) {
      router.replace(authenticated ? "/" : "/login");
    }
  }, [isLogin, router]);

  return signedIn === !isLogin ? <>{children}</> : null;
}
