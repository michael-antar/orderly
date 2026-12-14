import { type Session } from '@supabase/supabase-js';
import { AlertTriangle, User } from 'lucide-react';
import { useEffect, useState } from 'react';

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { api } from '@/lib/api';

import { useAuth } from '../../contexts/AuthContext';
import { Button } from '../ui/button';
import { AuthModal } from './AuthModal';

/**
 * Dropdown menu for user profile management.
 * Displays current session details (email/ID) and adapts its actions based on
 * whether the user is an anonymous guest or a fully registered (permanent) user.
 *
 * Side Effects:
 * - Reads global session state from `useAuth`.
 * - Can trigger the `signOut` method which mutates global auth state.
 */
export const UserProfile = () => {
  const { user, session, isPermanent, signOut } = useAuth();

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="icon">
          <User className="h-[1.2rem] w-[1.2rem]" />
          <span className="sr-only">Toggle user menu</span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent className="w-56" align="end">
        <DropdownMenuLabel>My Account</DropdownMenuLabel>
        <DropdownMenuSeparator />
        {isPermanent ? (
          <div className="px-2 py-1.5 text-sm">
            <p className="text-muted-foreground">Email</p>
            <p className="font-medium text-foreground truncate">{user?.email}</p>
          </div>
        ) : (
          <div className="p-2 text-sm text-muted-foreground flex items-start gap-2">
            <AlertTriangle className="h-4 w-4 mt-0.5 shrink-0" />
            <p>You're a guest. Sign up to save your data across devices.</p>
          </div>
        )}

        <div className="px-2 py-1.5 text-sm">
          <p className="text-muted-foreground">User ID</p>
          <p className="font-medium text-foreground truncate">{user?.id}</p>
          {session && <ApiIdentityStatus session={session} />}
        </div>
        <DropdownMenuSeparator />
        {isPermanent ? (
          <>
            <AuthModal defaultView="update-password">
              <DropdownMenuItem onSelect={(e) => e.preventDefault()}>Change Password</DropdownMenuItem>
            </AuthModal>
            <DropdownMenuItem
              onClick={signOut}
              className="text-destructive focus:text-destructive focus:bg-destructive/10"
            >
              Sign Out
            </DropdownMenuItem>
          </>
        ) : (
          <>
            <AuthModal defaultView="signup">
              <DropdownMenuItem onSelect={(e) => e.preventDefault()}>Sign Up</DropdownMenuItem>
            </AuthModal>
            <AuthModal defaultView="login">
              <DropdownMenuItem onSelect={(e) => e.preventDefault()}>Log In</DropdownMenuItem>
            </AuthModal>
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
};

function ApiIdentityStatus({ session }: { session: Session }) {
  const [result, setResult] = useState<{ session: Session; verified: boolean }>();

  useEffect(() => {
    const controller = new AbortController();
    const checkIdentity = async () => {
      let verified = false;
      try {
        const { data } = await api.GET('/api/me', {
          headers: { Authorization: `Bearer ${session.access_token}` },
          signal: AbortSignal.any([controller.signal, AbortSignal.timeout(5000)]),
        });
        verified = data?.id === session.user.id;
      } catch {
        // Identity status is informational; the Supabase session still drives the app.
      }
      if (!controller.signal.aborted) setResult({ session, verified });
    };

    void checkIdentity();
    return () => controller.abort();
  }, [session]);

  return (
    <p className="text-muted-foreground" role="status">
      {result?.session !== session
        ? 'Checking API identity…'
        : result.verified
          ? 'API identity verified'
          : 'API identity could not be verified'}
    </p>
  );
}
