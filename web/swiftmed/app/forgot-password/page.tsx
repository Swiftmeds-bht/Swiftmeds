import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = { title: "Forgot password" };

export default function ForgotPasswordPage() {
  return (
    <div className="page narrow auth-page">
      <h1>Forgot password?</h1>
      <p className="lead">Password reset email is not available yet. Contact SwiftMed support to verify your account and request a one-time reset link.</p>
      <p className="hint">Reset links expire after one hour and can only be used once.</p>
      <p className="auth-switch"><Link href="/login">Back to log in</Link></p>
    </div>
  );
}
