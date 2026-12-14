import createClient from 'openapi-fetch';

import { type paths } from '@/types/api.generated';

export const api = createClient<paths>();
