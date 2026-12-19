import { error } from '@sveltejs/kit';
import { serverApi } from '#lib/server/api.js';
import { PAGE_SIZE, pageExists, pageOffset, pageWithinWindow, parsePage } from '#lib/pagination.js';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ params, url, fetch }) => {
  const pageNumber = parsePage(url.searchParams);
  if (!pageWithinWindow(pageNumber)) error(404, 'Page not found');
  const api = serverApi(fetch);
  const curriculum = await api.publicCurriculum();
  const track = curriculum.tracks.find((item) => item.id === params.track);
  if (!track) error(404, 'Curriculum not found');
  const jobs = await api.publicCurriculumJobs(track.id, PAGE_SIZE, pageOffset(pageNumber));
  if (!pageExists(pageNumber, jobs.total)) error(404, 'Page not found');
  return { curriculum, track, jobs, pageNumber };
};
