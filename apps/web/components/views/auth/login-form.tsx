"use client";

import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useLogin } from "@/hooks/use-auth";
import { ApiError } from "@/lib/api-client";

export function LoginForm() {
  const [formData, setFormData] = useState({
    username: "",
    password: "",
  });

  const { mutate: login, isPending, error } = useLogin();
  const invalidCredentials = error instanceof ApiError && error.status === 401;
  const feedbackId = error
    ? "login-error"
    : isPending
      ? "login-status"
      : undefined;

  const handleChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    setFormData({
      ...formData,
      [e.target.id]: e.target.value,
    });
  };

  async function onSubmit(event: React.FormEvent) {
    event.preventDefault();
    login(formData);
  }

  return (
    <form onSubmit={onSubmit} className="space-y-6">
      <div className="space-y-4">
        <div className="space-y-2">
          <Label htmlFor="username">Username</Label>
          <Input
            id="username"
            name="username"
            type="text"
            autoComplete="username"
            aria-describedby={feedbackId}
            aria-invalid={invalidCredentials || undefined}
            disabled={isPending}
            required
            value={formData.username}
            onChange={handleChange}
          />
        </div>
        <div className="space-y-2">
          <Label htmlFor="password">Password</Label>
          <Input
            id="password"
            name="password"
            type="password"
            autoComplete="current-password"
            aria-describedby={feedbackId}
            aria-invalid={invalidCredentials || undefined}
            disabled={isPending}
            required
            value={formData.password}
            onChange={handleChange}
          />
        </div>
      </div>

      {error && (
        <p id="login-error" role="alert" className="text-sm text-destructive">
          {invalidCredentials
            ? "Incorrect username or password."
            : error.message || "Couldn’t sign in. Try again."}
        </p>
      )}
      <p id="login-status" role="status" className="sr-only">
        {isPending ? "Signing in…" : ""}
      </p>

      <Button className="h-10 w-full" type="submit" disabled={isPending}>
        {isPending ? "Signing in..." : "Sign in"}
      </Button>
    </form>
  );
}
