/** Where the picture of the person id is (PersonAvatar's src), undefined without one; picture is its version, as the
 * server gives it with them. */
export const pictureSrc = (id: string, picture?: string) =>
  picture ? `/api/social/people/${encodeURIComponent(id)}/picture?v=${encodeURIComponent(picture)}` : undefined;
